package main

import (
	"encoding/binary"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

// parseBandwidth 解析 bandwidth 字符串, e.g. "960M" => 960e6 bits/s
func parseBandwidth(bw string) uint64 {
	if bw == "" || bw == "0" {
		return 0
	}
	numStr := ""
	unit := ""
	for i := 0; i < len(bw); i++ {
		if bw[i] >= '0' && bw[i] <= '9' {
			numStr += string(bw[i])
		} else {
			unit = strings.ToUpper(bw[i:])
			break
		}
	}
	val, _ := strconv.ParseUint(numStr, 10, 64)
	switch unit {
	case "K":
		val *= 1000
	case "M":
		val *= 1000 * 1000
	case "G":
		val *= 1000 * 1000 * 1000
	}
	return val
}

// pps转换为带宽值
// - 1pps => 1个包1秒 => 1024字节 => 8192 bits => 8.192 kb
// - 1万pps => 10,000包/秒 => 10,000 * 1024字节 => ~10.24 MB/s => 10.24*8=81.92 ~= 82mb
func ppsToBandwidth(pps float64, packageLength int) string {
	// 计算每秒字节数
	bytesPerSecond := pps * float64(packageLength)
	// 转换为比特数
	bitsPerSecond := bytesPerSecond * 8

	// 定义单位及其阈值
	units := []struct {
		suffix    string
		threshold float64
	}{
		{"b", 1},
		{"kb", 1000},
		{"mb", 1000 * 1000},
		{"gb", 1000 * 1000 * 1000},
	}

	// 确定使用哪个单位
	unitIndex := len(units) - 1
	for i, unit := range units {
		if bitsPerSecond < unit.threshold*1000 {
			unitIndex = i
			break
		}
	}
	// 计算值并格式化
	value := bitsPerSecond / units[unitIndex].threshold
	formattedValue := fmt.Sprintf("%.2f", value)
	// 移除末尾的0和小数点
	formattedValue = strings.TrimRight(strings.TrimRight(formattedValue, "0"), ".")
	return formattedValue + units[unitIndex].suffix
}

// pps转换为上传/下载速度
func ppsToRate(pps float64, packageLength int) string {
	// 计算每秒字节数
	bytesPerSecond := pps * float64(packageLength)

	// 定义单位及其阈值
	units := []struct {
		suffix    string
		threshold float64
	}{
		{"B/s", 1},
		{"KB/s", 1000},
		{"MB/S", 1000 * 1000},
		{"GB/s", 1000 * 1000 * 1000},
	}

	// 确定使用哪个单位
	unitIndex := len(units) - 1
	for i, unit := range units {
		if bytesPerSecond < unit.threshold*1000 {
			unitIndex = i
			break
		}
	}
	// 计算值并格式化
	value := bytesPerSecond / units[unitIndex].threshold
	formattedValue := fmt.Sprintf("%.2f", value)
	// 移除末尾的0和小数点
	formattedValue = strings.TrimRight(strings.TrimRight(formattedValue, "0"), ".")
	return formattedValue + units[unitIndex].suffix
}

// encodeInt64 往包中写int64
func encodeInt64(b []byte, v int64) {
	binary.BigEndian.PutUint64(b, uint64(v))
}

// decodeInt64
func decodeInt64(b []byte) int64 {
	return int64(binary.BigEndian.Uint64(b))
}

// calcLatencyPercentiles 计算最小/最大/平均/p50/p90/p99
func calcLatencyPercentiles(arr []float64, offset int64) (string, string) {
	fmt.Printf("calcLatencyPercentiles\n")
	if len(arr) < 1 {
		return "{}", ""
	}
	sort.Float64s(arr)
	n := len(arr)
	minV := arr[0]
	maxV := arr[n-1]
	sum := 0.0
	for _, v := range arr {
		sum += v
	}
	avg := sum / float64(n)
	p50 := arr[int(float64(n)*0.50)]
	p90 := arr[int(float64(n)*0.90)]
	p99 := arr[int(float64(n)*0.99)]

	avg = avg - float64(offset)
	avgStr := fmt.Sprintf("%.2f", math.Abs(avg))
	fmt.Printf("avg:%.2f avgStr:%s\n", avg, avgStr)
	return fmt.Sprintf("{min=%.2f, max=%.2f, avg=%.2f, p50=%.2f, p90=%.2f, p99=%.2f}",
		minV-float64(offset), maxV-float64(offset), avg, p50-float64(offset), p90-float64(offset), p99-float64(offset)), avgStr
}

// parseParamFields e.g. "mode=uplink" "duration=10" ...
func parseParamFields(arr []string) map[string]string {
	m := make(map[string]string)
	for _, kv := range arr {
		parts := strings.Split(kv, "=")
		if len(parts) == 2 {
			m[parts[0]] = parts[1]
		}
	}
	return m
}
