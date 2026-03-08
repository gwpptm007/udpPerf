package main

import (
	"encoding/json"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type serverStats struct {
	Mode       string
	SentPkts   uint64
	SentBytes  uint64
	RecvPkts   uint64
	RecvBytes  uint64
	StartTime  time.Time
	EndTime    time.Time
	InTest     bool
	LastPacket time.Time

	ThreadCount int
	latencies   []float64
	muLatency   sync.Mutex

	finalStatData []byte       // 用于downlink模式下, 暂存 SERVER_STAT, 等客户端REQ_STAT时再发送
	clientRemote  *net.UDPAddr //出处客户端addr

	sendPhaseStart time.Time
	sendPhaseEnd   time.Time
}

var (
	sStat        = serverStats{}
	srvConn      *net.UDPConn
	muSvConn     sync.Mutex
	offsetServer int64 // 时间戳偏移  本地时间 - 服务器时间
	//tb                *TokenBucket
	//tb           *TokenBucketSmooth
)

func runServer(port int) {
	addr := fmt.Sprintf("0.0.0.0:%d", port) //端口固定
	udpAddr, err := net.ResolveUDPAddr("udp", addr)
	if err != nil {
		logError("[Server] ResolveUDPAddr error: " + err.Error())
		return
	}
	conn, err := net.ListenUDP("udp", udpAddr)
	if err != nil {
		logError("[Server] ListenUDP error: " + err.Error())
		return
	}
	srvConn = conn
	defer conn.Close()

	logInfo(fmt.Sprintf("[Server] Listening on port: %d (UDP)", port))

	go uplinkIdleChecker()

	buf := make([]byte, 65535)
	for {
		n, remote, err := conn.ReadFromUDP(buf)
		if err != nil {
			logDebug("[Server] readFromUDP err: " + err.Error())
			continue
		}
		msg := string(buf[:n])

		if msg == "HELLO" {
			// 获取当前时间戳（纳秒）
			timestamp := time.Now().UnixNano()
			// 发送响应
			response := fmt.Sprintf("READY %d", timestamp)
			conn.WriteToUDP([]byte(response), remote)
			logInfo(fmt.Sprintf("[Server] HELLO->READY with %s", remote.String()))
			continue
		}
		if strings.HasPrefix(msg, "TEST_PARAM") {
			handleTestParam(msg, remote)
			continue
		}

		if strings.HasPrefix(msg, "REQ_STAT") {
			// for downlink => client idle => request => now set EndTime=now
			if sStat.EndTime.IsZero() {
				sStat.EndTime = time.Now()
				logInfo("[Server] downlink => now set EndTime + build final stat.")
				serverWriteLogFinal()
				sStat.finalStatData = buildServerStat()
			}
			if len(sStat.finalStatData) > 0 {
				muSvConn.Lock()
				srvConn.WriteToUDP(sStat.finalStatData, remote)
				muSvConn.Unlock()
			}
			logInfo("-----------------downlink Tests completed-------------------")
			continue
		}

		// uplink => recv
		if sStat.InTest && sStat.Mode == "uplink" {
			if sStat.clientRemote == nil {
				sStat.clientRemote = remote
				logDebug("[Server] set clientRemote => " + remote.String())
			}
			sStat.LastPacket = time.Now()
			atomic.AddUint64(&sStat.RecvPkts, 1)
			atomic.AddUint64(&sStat.RecvBytes, uint64(n))
			// 解析末8字节时间戳 => 算单向延迟
			if n >= 8 {
				stamp := decodeInt64(buf[n-8 : n])
				if stamp > 0 {
					latMs := float64(time.Now().UnixNano()-stamp) / 1e6
					sStat.muLatency.Lock()
					sStat.latencies = append(sStat.latencies, latMs)
					sStat.muLatency.Unlock()
				}
			}
		}
	}
}

// uplink模式: 5s无包 => 结束 => 发送 stat
func uplinkIdleChecker() {
	for {
		time.Sleep(time.Second)
		if sStat.InTest && sStat.Mode == "uplink" {
			if time.Since(sStat.LastPacket) > inactivityTimeout {
				// 超过5s无包 => 结束
				sStat.EndTime = time.Now()
				sStat.InTest = false
				serverWriteLogFinal()
				data := buildServerStat()
				if sStat.clientRemote != nil && data != nil {
					logInfo("[Server] uplink idle => send stat to " + sStat.clientRemote.String())
					muSvConn.Lock()
					srvConn.WriteToUDP(data, sStat.clientRemote)
					muSvConn.Unlock()
				}
				logInfo("----------------uplink Tests completed-------------------")
			}
		}
	}
}

func handleTestParam(msg string, remote *net.UDPAddr) {
	fs := strings.Split(msg, " ")
	pm := parseParamFields(fs[1:])
	sStat = serverStats{
		Mode:       pm["mode"],
		InTest:     true,
		StartTime:  time.Now(),
		LastPacket: time.Now(),
	}
	sStat.sendPhaseStart = time.Now() // record start for actual sending

	dSec, _ := strconv.Atoi(pm["duration"])
	bw := pm["bw"]
	psz, _ := strconv.Atoi(pm["size"])
	th, _ := strconv.Atoi(pm["n"])
	if th < 1 {
		th = 1
	}
	sStat.ThreadCount = th

	cnt, _ := strconv.ParseInt(pm["count"], 10, 64)

	offsetServer, _ = strconv.ParseInt(pm["offset"], 10, 64)
	logInfo(fmt.Sprintf("[Server] Test param => mode=%s,dur=%ds,bw=%s,size=%d,threads=%d,count=%d,offset=%d",
		sStat.Mode, dSec, bw, psz, th, cnt, offsetServer))
	muSvConn.Lock()
	srvConn.WriteToUDP([]byte("PARAM_OK"), remote)
	muSvConn.Unlock()

	if sStat.Mode == "downlink" {
		go serverDownlink(remote, dSec, bw, psz, th, cnt)
	} else {
		// 延时关闭秒数
		inactivityTimeout = time.Duration(5) * time.Second
	}
}

func serverDownlink(remote *net.UDPAddr, dSec int, bwStr string, psize, threads int, countParam int64) {
	sStat.SentPkts = 0
	sStat.SentBytes = 0
	sStat.InTest = true
	sStat.clientRemote = remote
	sStat.sendPhaseStart = time.Now() // start sending

	endTime := time.Now().Add(time.Duration(dSec) * time.Second)

	totalBw := parseBandwidth(bwStr)
	var pps float64 = 0
	if totalBw > 0 && psize > 0 {
		pps = float64(totalBw) / 8.0 / float64(psize)
		msg := fmt.Sprintf("[Server] bwStr = %s => pps=%.2f", bwStr, pps)
		logInfo(msg)
	}
	// 根据countParam 和 d 计算出实际发送包数
	if countParam > 0 {
		pps = float64(countParam) / float64(dSec)
		msg := fmt.Sprintf("[Server] countParam = %d => pps=%.2f", countParam, pps)
		logInfo(msg)
	}
	var wg sync.WaitGroup
	var globalSent int64 = 0

	for i := 0; i < threads; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			myPps := pps / float64(threads) // 每线程分配pps
			start := time.Now()
			localSent := 0
			for {
				// 优先count
				if countParam > 0 {
					if atomic.LoadInt64(&globalSent) >= countParam {
						break
					}
				} else {
					if time.Now().After(endTime) || !sStat.InTest {
						break
					}
				}
				if myPps > 0 {
					waitPreciseRate(start, &localSent, myPps)
				}
				pkt := make([]byte, psize)
				encodeInt64(pkt[psize-8:], time.Now().UnixNano())
				muSvConn.Lock()
				n, err := srvConn.WriteToUDP(pkt, remote)
				//n, err := srvConn.Write(pkt)
				if err == nil && n == psize {
					localSent++
					atomic.AddInt64(&globalSent, 1)
					atomic.AddUint64(&sStat.SentPkts, 1)
					atomic.AddUint64(&sStat.SentBytes, uint64(n))
				}
				muSvConn.Unlock()
			}
		}(i)
	}
	wg.Wait()
	sStat.InTest = false
	sStat.sendPhaseEnd = time.Now() // end sending
	serverWriteLogFinal()
}

func serverWriteLogFinal() {
	var latCount = len(sStat.latencies)
	msg := fmt.Sprintf("[Server] FinalStats mode=%s, SentPkts=%d,SentBytes=%d, RecvPkts=%d,RecvBytes=%d, latCount=%d",
		sStat.Mode, sStat.SentPkts, sStat.SentBytes,
		sStat.RecvPkts, sStat.RecvBytes, latCount)
	logInfo(msg)
}

// buildServerStat => includes "Elapsed(with 5s UDP timeout)" + "SendDuration(no idle)"
func buildServerStat() []byte {
	if sStat.EndTime.IsZero() {
		sStat.EndTime = time.Now() // fallback
	}
	totalElapsed := sStat.EndTime.Sub(sStat.StartTime).Seconds() // 10s + 5s idle?
	if totalElapsed < 0.00001 {
		totalElapsed = 0.00001
	}

	// 实际的接收和发送时间（不包含5s udptimeout）
	sendPhaseDur := sStat.sendPhaseEnd.Sub(sStat.sendPhaseStart).Seconds() // excludes idle
	if sendPhaseDur < 0 {
		sendPhaseDur = 0
	}

	latStr := ""
	avgStr := ""
	if sStat.Mode == "uplink" && len(sStat.latencies) > 0 {
		latStr, avgStr = calcLatencyPercentiles(sStat.latencies, -offsetServer/1e6)
	}
	type sMsg struct {
		Cmd       string `json:"cmd"`
		Mode      string `json:"mode"`
		SentPkts  uint64 `json:"sent_pkts"`
		SentBytes uint64 `json:"sent_bytes"`
		RecvPkts  uint64 `json:"recv_pkts"`
		RecvBytes uint64 `json:"recv_bytes"`

		ElapsedDesc  string  `json:"elapsedDesc"`   // e.g. "with 5s UDP idle"
		Elapsed      float64 `json:"elapsed"`       // total test
		SendDuration float64 `json:"send_duration"` // exclude idle
		Latency      string  `json:"latency_percentiles,omitempty"`
		AvgRtt       string  `json:"avgRtt"`
	}
	resp := sMsg{
		Cmd:       "SERVER_STAT",
		Mode:      sStat.Mode,
		SentPkts:  sStat.SentPkts,
		SentBytes: sStat.SentBytes,
		RecvPkts:  sStat.RecvPkts,
		RecvBytes: sStat.RecvBytes,

		ElapsedDesc:  "Elapsed(with 5s UDP timeout)",
		Elapsed:      totalElapsed,
		SendDuration: sendPhaseDur,
		Latency:      latStr,
		AvgRtt:       avgStr,
	}
	data, _ := json.Marshal(resp)
	logServerStat(resp)
	return data
}
