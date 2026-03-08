



<h1 id="udpperf">udpPerf</h1>
<h2 id="e05dce83">简介</h2>
**udpPerf** 
基于 Go 语言开发的 UDP 性能测试工具，用于在客户端与服务端之间测试网络的带宽、丢包率、延迟等性能指标。在高并发场景下保持高精度，对高速网络进行压力测试与数据采集。

udpPerf 支持：

1. **服务端/客户端**模式切换；
2. **上行/下行**测试（uplink/downlink）；
3. **固定包数**(`--count`) 或 **固定时间**(`-d`) 的测试；
4. **可选带宽**(`-b`) 限速，方便模拟不同网络负载；
5. **多线程并发**(`-n`) 发包，以充分利用多核 CPU 能力。

本工具支持客户端→服务端（uplink）和 服务端→客户端（downlink）两种模式。

---

<h2 id="0c652e65">用法与示例</h2>
<h3 id="929738cf">服务端模式</h3>
启动服务端监听指定端口，等待客户端连接。

```plain
./udpPerf -s -p 7777 -o server.log
```

+ `-s`：服务端模式。
+ `-p <port>`：监听端口（如 `7777`）。
+ `-o server.log`：将日志输出到 `server.log` 文件（若省略 `-o`，则日志输出到控制台）。

<h3 id="70b68942">客户端模式</h3>
与指定 IP 的服务端进行通信并进行性能测试。

```plain
./udpPerf -c 172.16.70.20 -mode uplink -p 7777 -debug
```

+ `-c 172.16.70.20`：服务器 IP。
+ `-mode uplink`：上行模式（客户端发包）。
+ `-p 7777`：目标端口。
+ `-debug`：输出调试日志。

<h3 id="4e79204c">固定包数发送</h3>

```plain
./udpPerf -c 172.16.70.20 -mode uplink -p 7777 --count 100000 -l 1024 -b 410M -n 8
```

+ `--count 100000`：固定发送 10 万包后结束。
+ `-l 1024`：单包大小 1024 字节。
+ `-b 410M`：带宽上限约 410 Mbps。
+ `-n 8`：并发线程 8。

<h3 id="9ed668f6">固定时间发送</h3>

./udpPerf -c 172.16.70.20 -mode uplink -p 7777 -d 30s -l 1024 -b 820M -n 8


+ `-d 30s`：发包时长 30 秒。
+ `-l 1024`：单包大小 1024 字节。
+ `-b 820M`：带宽上限约 820 Mbps。
+ `-n 8`：并发线程 8。

<h3 id="d6a1a918">下行测试（downlink）</h3>
服务端发包、客户端接收。

1. **服务端**：


`./udpPerf -s -p 7777`


2. **客户端**：


`./udpPerf -c 172.16.70.20 -mode downlink -p 7777 -d 60s -l 1024 -b 410M`


服务器端在接收到客户端的参数后，开始发送 UDP 包。客户端收包，并在 30s 无包（或达到时长）后请求统计数据（REQ_STAT）以完成测试。

---

<h2 id="e11b6c5c">千兆(1G)网卡 8核16G 机器上 1024字节包的带宽计算</h2>
当包大小为 1024 字节（不含头部）时，可做如下估算：

1. **理论最大包大小 (位)**： 1024字节×8=8192比特
2. **1 Gbps 网卡理论最大 PPS**：  
   （1,000,000,000比特/秒）/（8192比特/包）~=122,070PPS   
    实际取约 **120,000 PPS**。 
3. **1 万 PPS (10kpps)**：  
   10,000 * 1024 字节 ≈ 10.24 MB/s ≈ 81.92 Mbps (约 `82M`) 
4. **2 万 PPS (20kpps)**：约 `164M`
5. **5 万 PPS (50kpps)**：约 `410M`
6. **8 万 PPS (80kpps)**：约 `655M`
7. **10 万 PPS (100kpps)**：约 `820M`

示例：若要发 10 万 PPS, 包大小 1024 字节，带宽约 820M，命令可参考：


`./udpPerf -c 172.16.70.20 -mode uplink -p 7777 -d 30s -l 1024 -b 820M -n 8`


若要发送固定包数：


`./udpPerf -c 172.16.70.20 -mode uplink -p 7777 --count 3000000 -l 1024 -b 820M -n 8`


约可在 30 秒内发出 300 万包。

---

<h2 id="7d4bdbed">高级说明</h2>   
1. **uplink**：客户端发包 → 服务器 30s 无包后 => 服务器端判定结束 => 返回统计。 <br>
2. **downlink**：服务器发包 → 客户端 30s 无包后 => 客户端发送 REQ_STAT => 服务端返回统计。<br>
3. **OneWayLat** 示例：<br>         
`OneWayLat={min=5.26, max=13.64, avg=5.52, p50=5.38, p90=5.93, p99=7.09}`   <br>
    - `min/max`：单包最小/最大延迟（毫秒）。   <br>
    - `avg`：平均延迟。   <br>
    - `p50` / `p90` / `p99`：统计分位数。<br>
    - 延迟计自发送 timestamp 与接收 timestamp 的差值，不考虑时钟同步偏差。<br>

---

<h2 id="9b000cd0">详细帮助信息（-h）</h2>
以下为程序内置的 `-h` 输出，便于参考：

```plain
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
    - downlink: 服务器发包 => 客户端30s无包 => 测试结束 => client请求统计
      (服务器发完后不立即发stats; 客户端idle后发"REQ_STAT" => 服务器回传统计)
    - -d <sec> / -count <N>: 指定发送时长(秒) / 指定包数(N)。若同时指定则优先-count

示例 / Examples:
--------------------------------------------
1) 服务器:
   udpPerf -s -p 7777        # 监听7777端口, 输出到终端
   udpPerf -s -p 7777 -o server.log   # 输出日志到 server.log

2) 客户端(只发N个包, uplink):
   udpPerf -c 172.16.70.20 -mode uplink -p 7777 -count 100000 -l 1024 -b 410M -n 8

3) 按时长发包 (例如60秒), 并指定带宽(410M bits/s) => 5w PPS:
   udpPerf -c 172.16.70.20 -mode uplink -p 7777 -d 60s -l 1024 -b 410M -n 4

4) 不设带宽-b => 带宽不设限:
   udpPerf -c 172.16.70.20 -mode uplink -p 7777 -d 30s -l 1024

5) 下行测试(downlink):
   服务器: udpPerf -s -p 7777
   客户端: udpPerf -c 172.16.70.20 -mode downlink -p 7777 -d 60s -l 1024 -b 410M

高级 / Advanced:
--------------------------------------------
(一) 千兆(1G)网卡, 1024字节包, 大致计算各种PPS:
    - 1pps => 1个包1秒 => 1024字节 => 8192 bits => 8.192 kb/s
    - 1万pps => ~82 Mbits/s
    - 2万pps => ~164 Mbits/s
    - 5万pps => ~410 Mbits/s
    - 8万pps => ~655 Mbits/s
    - 10万pps => ~820 Mbits/s

  示例命令: 发送 10万 pps, 1024字节包:
    udpPerf -c 172.16.70.20 -mode uplink -p 7777 -d 30s -l 1024 -b 820M -n 8
    # 或固定包数 300万:
    udpPerf -c 172.16.70.20 -mode uplink -p 7777 --count 3000000 -l 1024 -b 820M -n 8

(二) OneWayLat={min=5.26, max=13.64, avg=5.52, p50=5.38, p90=5.93, p99=7.09}
        - min/max: 单向延迟最小 / 最大值(毫秒)
        - avg: 平均值
        - p50/p90/p99: 分位数
        - 统计自发送timestamp到接收timestamp, 不考虑时钟不同步

选项 / Options:
  -b string
        带宽上限 bits/s, 0 => 不限 / Bandwidth limit, e.g. 100M, 1G (default "0")
  -c string
        客户端模式, 指定服务器IP / Client mode, specify server IP
  -count int
        若>0则只发指定包数后退出,优先于-d / If >0, send exactly N pkts then exit
  -d duration
        测试时长, e.g. 10s/60s (当 -count=0 时生效) (default 10s)
  -debug
        启用调试日志 / Enable debug logs
  -h    显示帮助 / Show help
  -l int
        包大小(字节), default=1024 / Packet size in bytes (default 1024)
  -mode string
        测试模式: uplink 上行client发包，server收包 / downlink 下行server发包，client收包 (default "uplink")
  -n int
        并发线程数, default=1 / Number of threads (default 1)
  -no
        是否禁用日志文件 / Disable file logging
  -o string
        日志文件名(缺省只输出到控制台) / Log file name (JSON)
  -p int
        UDP端口 / UDP port (default 7777)
  -s    服务器模式 / Server mode
```

---

<h2 id="7777">时序图</h2>

![](/doc/udpPerf时序图.png)

-----
<h2 id="5fb0e3e6">流程图</h2>

![](/doc/udpPerf流程图.png)

<h3 id="f411d0f1">说明</h3>
1. **服务端**<br>
    - 解析参数后进入服务端模式：初始化日志、监听端口、循环接收包，最后输出服务器侧统计。<br>
2. **客户端**<br>
    - 根据 `-mode` 判断是上行还是下行：<br>
        * 上行 `uplink`：客户端并发发包 → 等待时间/包数达成 → 输出客户端侧统计。<br>
        * 下行 `downlink`：服务端并发发包，客户端收包 → 客户端空闲 30s 后请求服务器侧统计 → 客户端输出统计。<br>


<h3 id="f411d0f44">千兆(1G)网卡，8核16G机器测试记录</h3>


1. **uplink上行测试**<br>

    固定发包时间 d 30s<br>
    `./udpPerf -c 172.16.70.20 -mode uplink -p 7777 -d 30s  -l 1024 -b 410M -n 8`

    | **Mode** | **PPS** | **Duration (s)** | **SentPkts (Client)** | **RecvPkts (Server)** | **Elapsed (s)** | **Loss** |
    | --- | --- | --- | --- | --- | --- | --- |
    | uplink | 10w | 30 | 3002714 | 2972674 | 30.36 | 1.00% |
    | uplink | 8w | 30 | 2398628 | 2381789 | 30.74 | 0.70% |
    | uplink | 5w | 30 | 1501456 | 1492654 | 30.06 | 0.59% |
    | uplink | 2w | 30 | 600576 | 599817 | 30.99 | 0.13% |
    | uplink | 1w | 30 | 300290 | 300263 | 30.87 | 0.01% |
    | uplink | 10.2w(max) | 30 | 3,067,666 | 3,047,591 | 30.05 | 0.65% |


    固定发包数count 10000<br>
    `./udpPerf -c 172.16.70.20 -mode uplink -p 7777 -count 100000  -l 1024 -b 410M -n 8`

    | **Mode** | **PPS** | **Count** | **SentPkts (Client)** | **RecvPkts (Server)** | **Elapsed (s)** | **Loss** |
    | --- | --- | --- | --- | --- | --- | --- |
    | uplink | 10w | 100000 | 100,007 | 99904 | 1.7 | 0.10% |
    | uplink | 8w | 100000 | 100,007 | 99529 | 1.45 | 0.48% |
    | uplink | 5w | 100000 | 100,007 | 99814 | 2.97 | 0.10% |
    | uplink | 2w | 100000 | 100,007 | 99872 | 4.48 | 0.13% |
    | uplink | 1w | 100000 | 100,007 | 100007 | 10.31 | 0.00% |


2. **downlink下行测试**<br>


    固定发包时间 d 30s <br>
    `./udpPerf -c 172.16.70.20 -mode downlink -p 7777 -d 30s  -l 1024 -b 410M -n 8`

    | **Mode** | **PPS** | **Duration (s)** | **SentPkts (Server)** | **RecvPkts (Client)** | **Elapsed (s)** | **Loss** |
    | --- | --- | --- | --- | --- | --- | --- |
    | downlink | 10w | 30 | 2953255 | 2931917 | 30.02 | 0.72% |
    | downlink | 8w | 30 | 2398600 | 2383133 | 30.02 | 0.64% |
    | downlink | 5w | 30 | 1501464 | 1486923 | 30.03 | 0.97% |
    | downlink | 2w | 30 | 600572 | 600226 | 30.03 | 0.06% |
    | downlink | 1w | 30 | 300284 | 300274 | 30.03 | 0.00% |
    | downlink | 10.2w(max) | 30 | 3097481 | 3063124 | 30.02 | 1.11% |


    固定发包数count 10000<br>
    `./udpPerf -c 172.16.70.20 -mode downlink -p 7777 -count 100000  -l 1024 -b 410M -n 8`

    | **Mode** | **PPS** | **Count** | **SentPkts (Server)** | **RecvPkts (Client)** | **Elapsed (s)** | **Loss** |
    | --- | --- | --- | --- | --- | --- | --- |
    | downlink | 10w | 100000 | 100,007 | 99562 | 1.02 | 0.44% |
    | downlink | 8w | 100000 | 100,007 | 99845 | 1.02 | 0.16% |
    | downlink | 5w | 100000 | 100,007 | 99683 | 2.02 | 0.32% |
    | downlink | 2w | 100000 | 100,007 | 100007 | 5.02 | 0.00% |
    | downlink | 1w | 100000 | 100,007 | 100007 | 10.02 | 0.00% |

<h3 id="f41321">参考开源项目</h3>

1. ethr  <br>
https://github.com/microsoft/ethr.git

2. iperf3  <br>
https://github.com/esnet/iperf.git