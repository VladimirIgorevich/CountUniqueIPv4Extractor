# Unique IPv4 IP Extractor

This Go application processes a large file containing IPv4 addresses, identifies unique IP addresses, and performs the operation in parallel for high performance. It uses memory-mapped files (mmap) and atomic operations to efficiently handle and process large datasets.

## Features

**Parallel Processing Pipeline**: Divides the file into chunks and uses **multiple goroutines** to process data in parallel, fully utilizing all available CPU cores.
- **High-Speed I/O via mmap**: Uses **memory-mapped file access** (`mmap`) to bypass standard file I/O overheads, enabling reading speeds up to the disk's maximum sequential read limit.
- **Memory-Efficient Uniqueness Check**: Employs **local BitSets** (bitmap structure) for minimal memory consumption ($\approx 512$ MB for all 4.2 billion IPs) and instantaneous uniqueness validation $O(1)$.
- **Optimized Synchronization**: Minimizes memory contention by using **local BitSets** per worker, followed by an efficient **Parallel BitSet Merging** phase to compute the final unique count.
- **Progress Tracking**: Shows real-time progress in terms of processed valid lines (M lines/s) and elapsed time.
## Requirements

- Go 1.18+ (for concurrent goroutines, atomic operations, etc.)
- A large text file containing IPv4 addresses (one per line).

## Setup

1. Clone or download the repository:

   ```bash
   git clone https://github.com/VladimirIgorevich/CountUniqueIPv4Extractor.git
   cd CountUniqueIPv4Extractor
   ```
## Run
   ```bash
   go run countUniqueIp.go <path-to-your-file>
   ```
## Performance Metrics
Metric			Value (Intel i5-2500K / SATA III)	Value (AMD 9950x / NVMe)	
I/O Speed		~0.53 GB/s				~4.34 GB/s
Processing Speed	~37 M lines/s				~300+ M lines/s
Total Time (109 GB)	~220 seconds				~27 seconds
