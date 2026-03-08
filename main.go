package main

import (
	"flag"
	"fmt"
	"os"
	"time"
)

// 全局命令行参数
var (
	help     bool
	isServer bool
	serverIP string
	port     int
	logFile  string
	noLog    bool
	debug    bool

	testMode    string
	duration    time.Duration
	bandwidth   string
	packetSize  int
	threadCount int
	countParam  int64 // 指定发包数(若>0,则优先)
	elapsed     int   // 等待结束时间 单位s
)

// usage 中英双语帮助
func usage() {
	fmt.Fprintf(os.Stderr, `
用法 / Usage:
--------------------------------------------
服务器 / Server:
    udpPerf -s [-p <port>] [-o <logfile>] [other options...]

客户端 / Client:
    udpPerf -c <serverIP> -mode <uplink|downlink> -p <port> 
             [-b <bandwidth>] [-d <duration>] [-l <pktSize>] 
             [-n <threads>] [-count <N>] ...

说明 / Description:
    - uplink: 客户端发包 => 服务器30s无包 => 测试结束 => server发送统计
    - downlink: 解析客户端命令 => 服务器发包 => 客户端30s无包 => 测试结束 => client请求统计
      (服务器发完后不立即发stats; 客户端收包完成后发"REQ_STAT" => 服务器回传统计)
    - -d <sec> 
	- -count <N>: 指定发送时长(秒) / 指定包数(N)

示例 / Examples:
--------------------------------------------
1) 服务器:
   udpPerf -s -p 7777        		  # 监听7777端口, 输出到终端
   udpPerf -s -p 7777 -o server.log   # 输出日志到 server.log

2) 客户端(只发N个包, uplink):
   udpPerf -c 172.16.70.20 -mode uplink -p 7777 -count 100000 -l 1024 -b 410M

3) 按时长发包 (例如60秒), 并指定带宽(410M bits/s) => 5w PPS:
   udpPerf -c 172.16.70.20 -mode uplink -p 7777 -d 60s -l 1024 -b 410M 

4) 不设带宽-b => 带宽不设限:
   udpPerf -c 172.16.70.20 -mode uplink -p 7777 -d 30s -l 1024

5) 下行测试(downlink):
   服务器: udpPerf -s -p 7777
   客户端: udpPerf -c 172.16.70.20 -mode downlink -p 7777 -d 60s -l 1024 -b 410M

高级 / Advanced:
--------------------------------------------
(一) 千兆(1G)网卡, 1024字节包, 大致计算各种PPS:
    - 1pps => 1个包1秒 => 1024字节 => 8192 bits => 8.192 kb/s
    - 1万pps => 10,000包/秒 => 10,000 * 1024字节 => ~10.24 MB/s => 10.24*8=81.92 ~= 82Mbits/s
    - 2万pps => 164 Mbits/s
    - 5万pps => 410 Mbits/s
    - 8万pps => 655 Mbits/s
    - 10万pps => 820 Mbits/s

  示例命令: 发送 10万 pps, 在 1024字节包条件下, bandwidth ~= 819.2M
    # 采用 -b 820M, 按时长:
    udpPerf -c 172.16.70.20 -mode uplink -p 7777 -d 30s -l 1024 -b 820M
    # 或者只发 --count=3,000,000 (~30秒 * 100k pps):
    udpPerf -c 172.16.70.20 -mode uplink -p 7777 --count 3000000 -l 1024 -b 820M

  最大化(1G网卡理论 ~1Gbps => ~100k pps, 1024字节), 
    -b 大约=950M ~ 1G 都可, 受限于网卡硬件，数据帧，内核切换处理等瓶颈

(二) OneWayLat={min=5.26, max=13.64, avg=5.52, p50=5.38, p90=5.93, p99=7.09}
	各字段含义:
	- min/max: 单向延迟的最小 / 最大值 (毫秒ms)
	- avg: 平均值
	- p50: 50分位 (一半包延迟 <= 5.38ms)
	- p90: 90分位
	- p99: 99分位
	从发送timestamp到接收timestamp的统计.

选项 / Options:
`)
	flag.PrintDefaults()
	os.Exit(1)
}

func init() {

	flag.BoolVar(&isServer, "s", false, "服务器模式 / Server mode")
	flag.StringVar(&serverIP, "c", "", "客户端模式, 指定服务器IP / Client mode, specify server IP")
	flag.IntVar(&port, "p", 7777, "UDP端口 / UDP port")

	flag.StringVar(&testMode, "mode", "uplink", "测试模式: uplink 上行client发包，server收包 / downlink 下行server发包，client收包")
	flag.DurationVar(&duration, "d", 10*time.Second, "测试时长, e.g. 10s/60s")
	flag.StringVar(&bandwidth, "b", "0", "带宽上限 bits/s, 0 => 不限 / Bandwidth limit, e.g. 100M, 1G")
	flag.IntVar(&packetSize, "l", 1024, "包大小(字节), default=1024 / Packet size in bytes")
	flag.IntVar(&threadCount, "n", 1, "并发发送线程数, default=1 / Number of threads")
	flag.Int64Var(&countParam, "count", 0, "若>0则只发指定包数后退出,优先于-d / If >0, send exactly N pkts then exit")

	flag.StringVar(&logFile, "o", "", "日志文件名(缺省只输出到控制台) / Log file name (JSON)")
	flag.BoolVar(&noLog, "no", false, "是否禁用日志文件 / Disable file logging")
	flag.BoolVar(&debug, "debug", false, "启用调试日志 / Enable debug logs")
	flag.BoolVar(&help, "h", false, "显示帮助 / Show help")
	flag.IntVar(&elapsed, "elapsed", 5, "等待结束时间(秒) / Wait for N seconds before exit")

	flag.Usage = usage
}

func main() {
	flag.Parse()

	if help {
		usage()
	}

	if port <= 0 {
		fmt.Println("Error: port 端口不合法")
		os.Exit(1)
	}
	if packetSize <= 0 {
		fmt.Println("Error: -l (packetSize) 包大小不合法")
		os.Exit(1)
	}
	if threadCount <= 0 {
		fmt.Println("Error: -n (threadCount) 线程数必须大于0")
		os.Exit(1)
	}
	if countParam < 0 {
		fmt.Println("Error: --count 包数不合法")
		os.Exit(1)
	}

	if isServer && serverIP != "" {
		fmt.Println("Error: 不能同时指定 -s 与 -c.")
		os.Exit(1)
	} else if !isServer && serverIP == "" {
		fmt.Println("Error: 客户端模式需要 -c <serverIP>.")
		os.Exit(1)
	}

	initLog(logFile, noLog, debug, true)
	defer logFini()

	if isServer {
		runServer(port)
	} else {
		runClient(serverIP, port, testMode, duration, bandwidth, packetSize, threadCount, countParam, elapsed)
	}
}
