package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type clientStats struct {
	Mode        string
	SentPkts    uint64
	SentBytes   uint64
	RecvPkts    uint64
	RecvBytes   uint64
	StartTime   time.Time
	EndTime     time.Time
	ThreadCount int

	sendStart time.Time
	sendEnd   time.Time

	latencies []float64
	muLatency sync.Mutex

	lastPacket   time.Time // 用于downlink 5s idle检测
	isReceiving  bool
	inTest       bool
	gotFinalStat bool   // 收到 SERVER_STAT
	OneWayLat    string // store final lat
}

var (
	cStat             clientStats
	sStatMerged       *serverStatMsg
	inactivityTimeout time.Duration
	muConn            sync.Mutex
	offset            int64         // 时间戳偏移  本地时间 - 服务器时间
	closeCh           chan struct{} // 网络测速关闭信号
)

type serverStatMsg struct {
	Cmd       string `json:"cmd"`
	Mode      string `json:"mode"`
	SentPkts  uint64 `json:"sent_pkts"`
	SentBytes uint64 `json:"sent_bytes"`
	RecvPkts  uint64 `json:"recv_pkts"`
	RecvBytes uint64 `json:"recv_bytes"`

	ElapsedDesc  string  `json:"elapsedDesc"` // "Elapsed(with s UDP timeout)"
	Elapsed      float64 `json:"elapsed"`
	SendDuration float64 `json:"send_duration"`
	Latency      string  `json:"latency_percentiles,omitempty"`
	AvgRtt       string  `json:"avgRtt"`
}

func runClient(
	sip string,
	port int,
	mode string,
	d time.Duration,
	bwStr string,
	psize, threads int,
	countParam int64,
	elapsed int,
) {
	// 初始化全局信号量
	closeCh = make(chan struct{})
	// 重置偏移量
	offset = 0
	// 延时关闭秒数 支持外部传入 默认为5s
	inactivityTimeout = time.Duration(elapsed) * time.Second
	// remote => serverIP:p
	rAddrStr := fmt.Sprintf("%s:%d", sip, port)
	rAddr, e2 := net.ResolveUDPAddr("udp", rAddrStr)
	if e2 != nil {
		logError("[Client] fail resolve remote:" + e2.Error())
		return
	}

	conn, err := net.DialUDP("udp", nil, rAddr)
	if err != nil {
		logError("[Client] DialUDP fail:" + err.Error())
		return
	}
	defer conn.Close()
	logInfo("[Client] HELLO handshake...")
	// 记录本地发送时间（纳秒）
	localSendTime := time.Now().UnixNano()
	muConn.Lock()
	conn.Write([]byte("HELLO"))
	muConn.Unlock()
	buf := make([]byte, 1024)
	conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	n, _, e := conn.ReadFromUDP(buf)
	// 解析数据 类似 READY 1622537600123456789
	logInfo(string(buf[:n]))
	rp := strings.Split(string(buf[:n]), " ")
	if e != nil || rp[0] != "READY" {
		logError("[Client] HELLO->READY fail")
		return
	}
	// 记录本地接收时间（纳秒）
	localReceiveTime := time.Now().UnixNano()
	logInfo("[Client] HELLO->READY success")
	// 解析服务器时间戳（纳秒）
	serverTimeStr := rp[1]
	serverTimeNS, err := strconv.ParseInt(serverTimeStr, 10, 64)
	if err != nil {
		log.Printf("解析服务器时间失败: %v", err)
	}
	// 计算往返时间（RTT）
	rtt := localReceiveTime - localSendTime
	// 计算服务器响应时的本地时间
	localResponseTime := localSendTime + rtt/2
	// 计算时间偏移量（本地时间 - 服务器时间）
	offset = localResponseTime - serverTimeNS
	offsetMsg := fmt.Sprintf("时间同步 RTT = %v, 偏移量 = %v", time.Duration(rtt), time.Duration(offset))
	logInfo(offsetMsg)
	// 发送 TEST_PARAM 添加时间偏移量
	cmd := fmt.Sprintf("TEST_PARAM mode=%s duration=%d bw=%s size=%d n=%d count=%d offset=%d",
		mode, int(d.Seconds()), bwStr, psize, threads, countParam, offset)
	muConn.Lock()
	conn.Write([]byte(cmd))
	muConn.Unlock()
	conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	n, _, e = conn.ReadFromUDP(buf)
	if e != nil || string(buf[:n]) != "PARAM_OK" {
		logError("[Client] param handshake fail or no PARAM_OK")
		return
	}
	logInfo("[Client] param handshake success")

	cStat = clientStats{
		Mode:        mode,
		ThreadCount: threads,
		StartTime:   time.Now(),
		inTest:      true,
		lastPacket:  time.Now(),
	}

	stopCh := make(chan bool)
	go clientReceiver(conn, stopCh)

	if mode == "uplink" {
		cStat.sendStart = time.Now()
		runClientUplink(d, bwStr, psize, threads, conn, countParam)
		cStat.sendEnd = time.Now()
		waitForServerStat()
	} else {
		// downlink => server发, client收
		cStat.isReceiving = true
		go downlinkIdleChecker(conn)
		waitForServerStat()
	}

	stopCh <- true
	cStat.EndTime = time.Now()
	//关闭进度日志输出协程
	close(closeCh)
	// 输出结果
	outputMergedStats(psize)
}

// downlink时, 5s无包 => client sends "REQ_STAT" => wait serverstat
func downlinkIdleChecker(conn *net.UDPConn) {
	// 开启协程启动进度日志输出
	go outPutProcess()
	for cStat.inTest {
		time.Sleep(time.Second)
		if cStat.isReceiving {
			if time.Since(cStat.lastPacket) > inactivityTimeout {
				// no packet for 5s => request stat
				cStat.isReceiving = false
				cStat.inTest = false
				fmt.Println("")
				logInfo("[Client] downlink 5s idle => request stat from server.")
				muConn.Lock()
				conn.Write([]byte("REQ_STAT"))
				muConn.Unlock()
				return
			}
		}
	}
}

// runClientUplink: 每条线程自己计算 target PPS, 进行“精确定时”
// 如果 countParam>0,则countParam/s 换算出每秒需要发送的包数
func runClientUplink(d time.Duration, bwStr string, psize, threads int, conn *net.UDPConn, countParam int64) {
	totalBw := parseBandwidth(bwStr)
	var pps float64
	if totalBw > 0 && psize > 0 {
		pps = float64(totalBw) / 8.0 / float64(psize)
		msg := fmt.Sprintf("[Client] bwStr = %s => pps=%.2f threads：%d", bwStr, pps, threads)
		logInfo(msg)
		// e.g. 410M => ~ 50k pps if psize=1024
	}
	// 根据countParam 和 d 计算出实际发送包数
	if countParam > 0 {
		pps = float64(countParam) / d.Seconds()
		msg := fmt.Sprintf("[Client] countParam = %d => pps=%.2f threads：%d", countParam, pps, threads)
		logInfo(msg)
	}
	endTime := time.Now().Add(d)
	// 全局包计数
	var globalCount int64 = 0
	// 开启协程启动进度日志输出
	go outPutProcess()
	var wg sync.WaitGroup
	for i := 0; i < threads; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			myPps := pps / float64(threads) // each thread PPS
			start := time.Now()
			sentCount := 0
			for {
				// 如果 -count>0, 达到globalCount>=count则退出
				if countParam > 0 {
					if atomic.LoadInt64(&globalCount) >= countParam {
						break
					}
				} else {
					// 否则按时间
					if time.Now().After(endTime) {
						break
					}
				}
				if myPps > 0 {
					waitPreciseRate(start, &sentCount, myPps)
				}
				pkt := make([]byte, psize)
				encodeInt64(pkt[psize-8:], time.Now().UnixNano())
				muConn.Lock()
				n, e := conn.Write(pkt)
				if e == nil && n == psize {
					sentCount++
					atomic.AddInt64(&globalCount, 1)
					atomic.AddUint64(&cStat.SentPkts, 1)
					atomic.AddUint64(&cStat.SentBytes, uint64(n))
				} else {
					logError("[Client] send pkt fail: " + e.Error())
				}
				muConn.Unlock()
			}
		}()
	}
	wg.Wait()
}

// clientReceiver: 收包
func clientReceiver(conn *net.UDPConn, stop chan bool) {
	buf := make([]byte, 65535)
	for {
		select {
		case <-stop:
			return
		default:
			conn.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
			n, _, err := conn.ReadFromUDP(buf)
			if err != nil {
				continue
			}
			atomic.AddUint64(&cStat.RecvPkts, 1)
			atomic.AddUint64(&cStat.RecvBytes, uint64(n))

			if cStat.Mode == "downlink" && cStat.isReceiving {
				cStat.lastPacket = time.Now()
				if n >= 8 {
					stamp := decodeInt64(buf[n-8 : n])
					if stamp > 0 {
						latMs := float64(time.Now().UnixNano()-stamp) / 1e6
						cStat.muLatency.Lock()
						cStat.latencies = append(cStat.latencies, latMs)
						cStat.muLatency.Unlock()
					}
				}
			}
			msg := string(buf[:n])
			if strings.HasPrefix(msg, "{\"cmd\":\"SERVER_STAT\"") {
				if !cStat.gotFinalStat {
					cStat.gotFinalStat = true
					var s serverStatMsg
					json.Unmarshal(buf[:n], &s)
					sStatMerged = &s
					fmt.Println("")
					logInfo("[Client] recv SERVER_STAT from server.")
				}
			}
		}
	}
}

func waitForServerStat() {
	deadline := time.Now().Add(30 * time.Minute)
	for {
		if time.Now().After(deadline) {
			logDebug("[Client] waitForServerStat timed out.")
			return
		}
		if sStatMerged != nil {
			logDebug("[Client] waitForServerStat sees sStatMerged => break!")
			return
		}
		time.Sleep(300 * time.Millisecond)
	}
}

func outputMergedStats(psize int) {
	if sStatMerged == nil {
		logInfo("[Client] No SERVER_STAT => incomplete test.")
		return
	}
	// unify latencies
	// if uplink => lat from server => sStatMerged.Latency
	// if downlink => lat from client => cStat.latencies
	var oneWayLat = ""
	var avgRttStr = ""
	if cStat.Mode == "downlink" && len(cStat.latencies) > 0 {
		oneWayLat, avgRttStr = calcLatencyPercentiles(cStat.latencies, offset/1e6)
	} else if cStat.Mode == "uplink" && sStatMerged.Latency != "" {
		oneWayLat = sStatMerged.Latency
		avgRttStr = sStatMerged.AvgRtt
	}

	// PPS => # pkts / "actual send phase"
	// uplink => client side send phase
	// downlink => server side send phase => from sStatMerged.send_duration
	var actualSendDur float64 = 0
	if cStat.Mode == "uplink" {
		sendSec := cStat.sendEnd.Sub(cStat.sendStart).Seconds()
		if sendSec < 0.00001 {
			sendSec = 0.00001
		}
		actualSendDur = sendSec
	} else {
		// downlink => use sStatMerged.SendDuration
		actualSendDur = sStatMerged.SendDuration
		if actualSendDur < 0.00001 {
			actualSendDur = 0.00001
		}
	}

	//calc PPS
	var sp = cStat.SentPkts
	var rp = cStat.RecvPkts
	sendPps := float64(sp) / actualSendDur
	recvPps := float64(rp) / actualSendDur

	//calc loss
	var lossRate float64 = 0
	var sendTotal uint64 = 0
	var recvTotal uint64 = 0

	//带宽 kb mb gb
	var bandwidth string = ""
	var bandDes string = ""

	//速度 KB/s MB/s GB/s
	var rate string = ""
	var rateDes string = ""
	if cStat.Mode == "uplink" {
		if sp > 0 {
			sendTotal = sp
			recvTotal = sStatMerged.RecvPkts
			if sStatMerged.RecvPkts >= sp {
				lossRate = 0
			} else {
				lossRate = float64(sp-sStatMerged.RecvPkts) / float64(sp) * 100
			}
			bandwidth = ppsToBandwidth(sendPps, psize)
			bandDes = "上行"

			rate = ppsToRate(sendPps, psize)
			rateDes = "上传"
		}
	} else {
		if sStatMerged.SentPkts > 0 {
			sendTotal = sStatMerged.SentPkts
			recvTotal = rp
			if rp >= sStatMerged.SentPkts {
				lossRate = 0
			} else {
				lossRate = float64(sStatMerged.SentPkts-rp) / float64(sStatMerged.SentPkts) * 100
			}
		}
		bandwidth = ppsToBandwidth(recvPps, psize)
		bandDes = "下行"

		rate = ppsToRate(recvPps, psize)
		rateDes = "下载"
	}

	var lostTotal int64 = 0
	lostTotal = int64(sendTotal) - int64(recvTotal)
	if lostTotal < 0 {
		lostTotal = 0
		recvTotal = sendTotal
	}

	msg := fmt.Sprintf("[Client] Final => mode=%s, threads=%d,"+
		" client(SentPkts=%d,RecvPkts=%d), SendPps=%.2f,RecvPps=%.2f,"+
		" server(SentPkts=%d,RecvPkts=%d, %s=%.2f), OneWayLat=%s",
		cStat.Mode, cStat.ThreadCount,
		sp, rp, sendPps, recvPps,
		sStatMerged.SentPkts, sStatMerged.RecvPkts,
		sStatMerged.ElapsedDesc, sStatMerged.Elapsed, oneWayLat)
	logInfo(msg)

	totalMsg := fmt.Sprintf("统计: 平均RTT延时=%sms, 丢包率=%.2f%%(接收包总数=%d 发送包总数=%d 丢包总数=%d), %s带宽=%s, %s速度=%s",
		avgRttStr, lossRate, recvTotal, sendTotal, lostTotal, bandDes, bandwidth, rateDes, rate)
	logInfo(totalMsg)
}

// 添加测试过程中...输出，用于用户感知进度
func outPutProcess() {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			fmt.Printf(".")
		case <-closeCh:
			return
		}
	}
}
