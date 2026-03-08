/*
 * @Author: wangqi wangqi@zhizhangyi.com
 * @Date: 2025-01-02 11:30:34
 * @LastEditors: wangqi wangqi@zhizhangyi.com
 * @LastEditTime: 2025-01-02 11:30:45
 * @FilePath: \udpPerf\ratelimit.go
 * @Description: 这是默认设置,请设置`customMade`, 打开koroFileHeader查看配置 进行设置: https://github.com/OBKoro1/koro1FileHeader/wiki/%E9%85%8D%E7%BD%AE
 */
package main

import (
	"time"
)

// waitPreciseRate: 线程内平滑速率控制
// start: 本线程开始时间
// sentCount: 当前已发送的包数
// ppsThread: 该线程目标 PPS
func waitPreciseRate(start time.Time, sentCount *int, ppsThread float64) {
	// 发送下一个包应在 (start + (sent+1)/ppsThread)
	nextPacketIndex := float64(*sentCount + 1)
	nextTime := start.Add(time.Duration((nextPacketIndex/ppsThread)*1e9) * time.Nanosecond)
	now := time.Now()
	if now.Before(nextTime) {
		sleepDur := nextTime.Sub(now)
		if sleepDur > 0 {
			time.Sleep(sleepDur)
		}
	}
}
