package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strings"
	"sync"
	"time"
)

// logMessage: 通用日志结构
type logMessage struct {
	Time    string `json:"time"`
	Level   string `json:"level"`
	Message string `json:"message"`
}

// 全局变量
var (
	loggerDebug   bool     // 是否输出debug
	logFileHandle *os.File // 文件句柄
	logChan       chan *logMessage
	wgLog         sync.WaitGroup // 用于等待日志goroutine完成
	doneCh        = make(chan struct{})
	muInit        sync.Mutex // 确保initLog只初始化一次
	isInitialized bool       // 是否已初始化
)

// initLog: 初始化日志, 启动goroutine
// fileName: 日志文件名(若非空, 则写入文件; 若空, 仅输出到控制台)
// noOutput: 若true => 不输出任何日志
// debug: 是否输出debug
// dualOutput: 若true => 同时输出到控制台 & 文件; 若false => 仅输出到文件
func initLog(fileName string, noOutput bool, debug bool, dualOutput bool) {
	muInit.Lock()
	defer muInit.Unlock()

	if isInitialized {
		return
	}
	isInitialized = true

	loggerDebug = debug

	if noOutput {
		// 不输出任何日志 => 直接返回, 不开goroutine
		logChan = make(chan *logMessage) // 不用?
		close(logChan)
		return
	}

	// 若fileName非空 => 打开文件
	var f *os.File
	if fileName != "" {
		var err error
		f, err = os.OpenFile(fileName, os.O_CREATE|os.O_APPEND|os.O_RDWR, 0644)
		if err != nil {
			fmt.Printf("Failed to open log file:%v\n", err)
			f = nil
		}
	}
	logFileHandle = f

	// 设置Go默认日志不加前缀
	log.SetFlags(0)

	// 建立channel
	logChan = make(chan *logMessage, 100)

	// 启动后台goroutine
	wgLog.Add(1)
	go func() {
		defer wgLog.Done()
		for m := range logChan {
			out := toJsonOneLine(*m)

			// 1) 写到文件(若f != nil)
			if logFileHandle != nil {
				log.SetOutput(logFileHandle)
				log.Println(out)
			}

			// 2) 若 dualOutput==true => 再输出到控制台
			if dualOutput || logFileHandle == nil {
				// 如果dualOutput=true或没文件,都要输出到控制台
				fmt.Println(out)
			}
		}
		// 通道关闭 => goroutine结束 => flush日志
		if logFileHandle != nil {
			logFileHandle.Sync()
			// logFileHandle.Close()
		}
		close(doneCh)
	}()
}

// logFini: 程序退出前调用, flush所有日志
func logFini() {
	// 1) 关闭通道 => goroutine会读完后退出
	if logChan != nil {
		close(logChan)
	}
	// 2) 等待goroutine结束
	<-doneCh
	wgLog.Wait()
	// 3) 若需要,可close文件
	if logFileHandle != nil {
		logFileHandle.Close()
		logFileHandle = nil
	}
}

// writeLog: 将日志消息推送到channel => goroutine异步写
func writeLog(level, msg string) {
	if logChan == nil {
		return
	}
	if level == "DEBUG" && !loggerDebug {
		return
	}
	nowFmt := time.Now().Format("2006-01-02 15:04:05.000")
	lm := &logMessage{
		Time:    nowFmt,
		Level:   level,
		Message: msg,
	}
	select {
	case logChan <- lm:
	// ok
	default:
		// 若channel满了 =>阻塞or丢弃
		logChan <- lm // 这里也可以阻塞等待
	}
}

func logInfo(msg string)  { writeLog("INFO", msg) }
func logError(msg string) { writeLog("ERROR", msg) }
func logDebug(msg string) {
	if loggerDebug {
		writeLog("DEBUG", msg)
	}
}

// logServerStat: 示例: server记录统计
// 也可像logInfo(...)一样 => push到channel => goroutine再多路输出
func logServerStat(obj interface{}) {
	nowFmt := time.Now().Format("2006-01-02 15:04:05.000")
	logData := map[string]interface{}{
		"time":        nowFmt,
		"level":       "INFO",
		"desc":        "Sent SERVER_STAT",
		"server_stat": obj,
	}
	b, _ := json.Marshal(logData)

	if logChan == nil {
		return
	}
	select {
	case logChan <- &logMessage{
		Time:    nowFmt,
		Level:   "INFO",
		Message: string(b),
	}:
	default:
		logChan <- &logMessage{
			Time:    nowFmt,
			Level:   "INFO",
			Message: string(b),
		}
	}
}

// toJsonOneLine => 序列化为单行json
func toJsonOneLine(lm logMessage) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "")
	_ = enc.Encode(lm)
	return strings.TrimSpace(buf.String())
}
