/**
 * count unique IP in large file
 */
package main

import (
	"fmt"
	"math/bits"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)
// Constants
const TOTAL_IPS           = uint64(1) << 32    // 4 bytes for IPv4
const PROGRESS_EVERY      = 10_000_000    	   // show progress every N lines
const OVERLAP             = 16                 // overlap buffer for chunk alignment (max IPv4 line: "255.255.255.255\n" = 16 bytes)

type parserState struct {
	ip		 int 	
	octet		 int 
	state		 int 	// 0=start, 1-4=octet count, -1=invalid
	octetDigitCount int
	linesLocal      uint64	// lines counter
}
// Functions
func main() {
	// filepath to ip_addresses in CLI
	// ./unique_ipv4_multi filepath 	
	if len(os.Args) != 2 {
		fmt.Println("Usage: go run unique_ipv4_multi_mmap.go <file>")
		return
	}

	filePath := os.Args[1]
	
	// Validate file path is not empty
	if filePath == "" {
		fmt.Println("Error: File path cannot be empty")
		return
	}
	
	// Validate file exists and get info
	fileInfo, err := os.Stat(filePath)
	if err != nil {
		if os.IsNotExist(err) {
			fmt.Println("Error: File does not exist:", filePath)
		} else if os.IsPermission(err) {
			fmt.Println("Error: Permission denied:", filePath)
		} else {
			fmt.Println("File error:", err)
		}
		return
	}
		
	fileSize := fileInfo.Size()

	startTime := time.Now()
	numCPU := runtime.NumCPU()
	fmt.Printf("START: %s\n", startTime.Format("2006-01-02 15:04:05.000 MST"))
	fmt.Printf("File: %d GB | Goroutines: %d\n", fileSize/(1024*1024*1024), numCPU)

	file, err := os.Open(filePath)
	if err != nil {
		fmt.Println("Open error:", err)
		return
	}
	defer file.Close()

	// mmap file
	data, err := syscall.Mmap(int(file.Fd()), 0, int(fileSize), syscall.PROT_READ, syscall.MAP_SHARED)
	if err != nil {
		fmt.Println("Mmap error:", err)
		return
	}
	defer syscall.Munmap(data)

	// Prepare BitSets and wait group
	bitsets := make([]*BitSet, numCPU)
	var wg sync.WaitGroup
	var processedLines atomic.Uint64

	chunkSize := fileSize / int64(numCPU)

	for i := 0; i < numCPU; i++ {
		bitsets[i] = NewBitSet()
		wg.Add(1)

		startOffset := int64(i) * chunkSize
		endOffset := startOffset + chunkSize
		
		if i == numCPU-1 {
			endOffset = fileSize
		}

		readStart := startOffset
		if i > 0 {
			readStart -= OVERLAP
			if readStart < 0 {
				readStart = 0
			}
		}
		
		readEnd := endOffset
		buffer := data[readStart:readEnd] 
		
		linesCountEndIndex := int(endOffset - readStart) 

		startByte := 0
		if readStart < startOffset {
			for startByte < len(buffer) && buffer[startByte] != '\n' {
				startByte++
			}
			if startByte < len(buffer) {
				startByte++
			}
		}
		
		adjustedLinesCountEndIndex := linesCountEndIndex - startByte

		go func(id int, buffer []byte, bitset *BitSet, startByte int, adjustedLinesCountEndIndex int) {
			defer wg.Done()
			
			state := processBlock(buffer[startByte:], bitset, &processedLines, startTime, adjustedLinesCountEndIndex)
			if state.linesLocal > 0 {
				processedLines.Add(state.linesLocal)
			}
		}(i, buffer, bitsets[i], startByte, adjustedLinesCountEndIndex)
	}

	wg.Wait()

	// merge BitSets
	fmt.Println("Starting parallel merge of BitSets...")
	final := mergeBitsetsParallel(bitsets) 

	unique := final.Count()
	totalLines := processedLines.Load()

	elapsedSec := time.Since(startTime).Seconds()

	endTime := time.Now()
	fmt.Printf("END: %s\n", endTime.Format("2006-01-02 15:04:05.000 MST"))
	fmt.Printf("Unique IPs: %d\n", unique)
	fmt.Printf("Duration: %.3f sec\n", elapsedSec)
	fmt.Printf("Speed: %.2f GB/s | %.2f M lines/s\n",
		float64(fileSize)/(elapsedSec*1e9), float64(totalLines)/(elapsedSec*1e6))
}

// mergeBitsetsParallel, processBlock, BitSet
func mergeBitsetsParallel(sets []*BitSet) *BitSet {
	final := NewBitSet()
	numCPU := runtime.NumCPU()

	totalLength := len(final.data)
	chunkSize := totalLength / numCPU 

	var wg sync.WaitGroup

	for t := 0; t < numCPU; t++ {
		wg.Add(1)

		start := t * chunkSize
		end := start + chunkSize
		if t == numCPU-1 {
			end = totalLength 
		}

		go func(start, end int) {
			defer wg.Done()
			
			for i := start; i < end; i++ {
				var mergedVal uint64
				for _, bs := range sets {
					mergedVal |= bs.data[i]
				}
				final.data[i] = mergedVal
			}
		}(start, end)
	}

	wg.Wait()
	return final
}

func processBlock(buffer []byte, bs *BitSet, processedLines *atomic.Uint64, startTime time.Time, linesCountEndIndex int) parserState {
	p := 0
	end := len(buffer)
	state := parserState{}

	for p < end {
		c := buffer[p]
		p++

		if c >= '0' && c <= '9' {
			if state.state >= 0 {
				state.octet = state.octet*10 + int(c-'0')
				state.octetDigitCount++
				if state.octet > 255 || state.octetDigitCount > 3 {
					state.state = -1
				}
			}
		} else if c == '.' || c == '\n' {
			if state.state >= 0 {
				if state.octetDigitCount == 0 || state.state >= 4 {
					state.state = -1
				} else {
					state.ip = (state.ip << 8) | state.octet
					state.state++
				}
			}
			state.octet = 0
			state.octetDigitCount = 0

			if c == '\n' {
				if state.state == 4 {
					bs.Set(uint(state.ip))
					
					if p < linesCountEndIndex {
						state.linesLocal++
					}

					if state.linesLocal >= PROGRESS_EVERY {
						processedLines.Add(state.linesLocal)
						state.linesLocal = 0
						count := processedLines.Load()
						elapsed := time.Since(startTime).Seconds()
						speed := float64(count) / elapsed / 1e6
						fmt.Printf("Progress: %dM valid lines | %.2f M/s | %.1f sec\n",
							count/1_000_000, speed, elapsed)
					}
				}
				state.ip = 0
				state.state = 0
			}
		} else if c != '\r' {
			state.state = -1
		}
	}

	return state
}

type BitSet struct {
	data []uint64
}

func NewBitSet() *BitSet {
	return &BitSet{data: make([]uint64, TOTAL_IPS/64)}
}

func (b *BitSet) Set(i uint) {
	idx := i >> 6
	bit := i & 0x3f
	b.data[idx] |= 1 << bit
}

func (b *BitSet) Count() uint64 {
	var count uint64
	for _, v := range b.data {
		count += uint64(bits.OnesCount64(v))
	}
	return count
}