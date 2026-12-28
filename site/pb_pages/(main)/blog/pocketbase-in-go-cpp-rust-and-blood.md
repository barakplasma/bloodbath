---
title: "PocketBase in Go, C++, Rust and Blood: speed and memory"
description: I ran the same benchmark on PocketBase and on ports of it to C++, Rust and Blood. Rust and C++ answered the most requests in most tests, and Blood used about a tenth of the memory of the other three.
date: 2026-12-27T22:14:56-08:00
author: Ben Allfree
tags: performance, benchmarks
image: /blog/img/pocketbase-in-go-cpp-rust-and-blood-social.png
---

I have ports of PocketBase to three other languages: C++, Rust and [Blood](https://github.com/anomalyco/blood). Each one came with its own benchmark, and the numbers didn't agree with each other. I couldn't even explain why the same Go program had a different size in each of them. So I built all four the same way and ran them through one test.

The Go numbers are for PocketBase 0.43.3 itself, not PocketOne.

<figure id="memory-and-speed" class="line-chart">
  <figcaption>Memory and speed of each program</figcaption>
  <svg viewBox="0 0 720 390" role="img" aria-label="Go: 1,770 MB and 25,507 requests per second, C++: 1,493 MB and 35,754 requests per second, Rust: 1,249 MB and 40,460 requests per second, Blood: 140 MB and 10,714 requests per second">
    <line class="grid" x1="62" x2="700" y1="330.0" y2="330.0"/><text x="54" y="335.0" text-anchor="end">0</text>
    <line class="grid" x1="62" x2="700" y1="268.0" y2="268.0"/><text x="54" y="273.0" text-anchor="end">10,000</text>
    <line class="grid" x1="62" x2="700" y1="206.0" y2="206.0"/><text x="54" y="211.0" text-anchor="end">20,000</text>
    <line class="grid" x1="62" x2="700" y1="144.0" y2="144.0"/><text x="54" y="149.0" text-anchor="end">30,000</text>
    <line class="grid" x1="62" x2="700" y1="82.0" y2="82.0"/><text x="54" y="87.0" text-anchor="end">40,000</text>
    <line class="grid" x1="62" x2="700" y1="20.0" y2="20.0"/><text x="54" y="25.0" text-anchor="end">50,000</text>
    <text x="62.0" y="352" text-anchor="middle">0</text>
    <text x="221.5" y="352" text-anchor="middle">500</text>
    <text x="381.0" y="352" text-anchor="middle">1,000</text>
    <text x="540.5" y="352" text-anchor="middle">1,500</text>
    <text x="700.0" y="352" text-anchor="middle">2,000</text>
    <text x="381.0" y="380" text-anchor="middle">Highest memory, MB</text><text x="62" y="8">Requests per second</text>
    <g class="after"><circle cx="626.5" cy="171.9" r="7"/><text class="name" x="640.5" y="176.9" text-anchor="start">Go</text><circle class="hit" cx="626.5" cy="171.9" r="20"><title>Go: 1,770 MB, 25,507 requests per second</title></circle></g>
    <g class="after"><circle cx="538.1" cy="108.3" r="7"/><text class="name" x="552.1" y="113.3" text-anchor="start">C++</text><circle class="hit" cx="538.1" cy="108.3" r="20"><title>C++: 1,493 MB, 35,754 requests per second</title></circle></g>
    <g class="after"><circle cx="460.5" cy="79.1" r="7"/><text class="name" x="446.5" y="84.1" text-anchor="end">Rust</text><circle class="hit" cx="460.5" cy="79.1" r="20"><title>Rust: 1,249 MB, 40,460 requests per second</title></circle></g>
    <g class="after"><circle cx="106.7" cy="263.6" r="7"/><text class="name" x="120.7" y="268.6" text-anchor="start">Blood</text><circle class="hit" cx="106.7" cy="263.6" r="20"><title>Blood: 140 MB, 10,714 requests per second</title></circle></g>
  </svg>
  <details><summary>The numbers</summary><table><thead><tr><th></th><th>Highest memory</th><th>Requests per second</th></tr></thead><tbody><tr><td>Go</td><td>1,770 MB</td><td>25,507</td></tr><tr><td>C++</td><td>1,493 MB</td><td>35,754</td></tr><tr><td>Rust</td><td>1,249 MB</td><td>40,460</td></tr><tr><td>Blood</td><td>140 MB</td><td>10,714</td></tr></tbody></table></details>
</figure>

The speed here is a mix of reads and writes from 32 clients. The memory is the most each program used during the whole set of everyday requests, with up to 256 clients.

Blood stayed at 140 MB, and the others used between 1,250 and 1,770 MB. Blood also answered 10,700 requests per second, where Rust answered 40,500.

### Speed

These are requests per second with 32 clients. Each row has its own scale:

<figure id="speed" class="bar-chart">
  <figcaption>
    <span class="bar-key go">Go</span>
    <span class="bar-key cpp">C++</span>
    <span class="bar-key rust">Rust</span>
    <span class="bar-key blood">Blood</span>
  </figcaption>
  <div class="bar-group"><span>Read one record</span>
    <div>
      <div class="bar-line go" title="Go: 36,481"><span class="bar" style="--w: 45.6%"></span><span>36,481</span></div>
      <div class="bar-line cpp" title="C++: 44,462"><span class="bar" style="--w: 55.5%"></span><span>44,462</span></div>
      <div class="bar-line rust" title="Rust: 56,048"><span class="bar" style="--w: 70.0%"></span><span>56,048</span></div>
      <div class="bar-line blood" title="Blood: 10,212"><span class="bar" style="--w: 12.8%"></span><span>10,212</span></div>
    </div>
  </div>
  <div class="bar-group"><span>List 100 records</span>
    <div>
      <div class="bar-line go" title="Go: 6,730"><span class="bar" style="--w: 21.3%"></span><span>6,730</span></div>
      <div class="bar-line cpp" title="C++: 20,170"><span class="bar" style="--w: 63.8%"></span><span>20,170</span></div>
      <div class="bar-line rust" title="Rust: 22,138"><span class="bar" style="--w: 70.0%"></span><span>22,138</span></div>
      <div class="bar-line blood" title="Blood: 4,054"><span class="bar" style="--w: 12.8%"></span><span>4,054</span></div>
    </div>
  </div>
  <div class="bar-group"><span>Filter and sort</span>
    <div>
      <div class="bar-line go" title="Go: 6,280"><span class="bar" style="--w: 19.0%"></span><span>6,280</span></div>
      <div class="bar-line cpp" title="C++: 17,201"><span class="bar" style="--w: 52.1%"></span><span>17,201</span></div>
      <div class="bar-line rust" title="Rust: 23,115"><span class="bar" style="--w: 70.0%"></span><span>23,115</span></div>
      <div class="bar-line blood" title="Blood: 4,878"><span class="bar" style="--w: 14.8%"></span><span>4,878</span></div>
    </div>
  </div>
  <div class="bar-group"><span>Create</span>
    <div>
      <div class="bar-line go" title="Go: 10,637"><span class="bar" style="--w: 47.3%"></span><span>10,637</span></div>
      <div class="bar-line cpp" title="C++: 15,729"><span class="bar" style="--w: 70.0%"></span><span>15,729</span></div>
      <div class="bar-line rust" title="Rust: 15,411"><span class="bar" style="--w: 68.6%"></span><span>15,411</span></div>
      <div class="bar-line blood" title="Blood: 8,444"><span class="bar" style="--w: 37.6%"></span><span>8,444</span></div>
    </div>
  </div>
  <div class="bar-group"><span>Password login</span>
    <div>
      <div class="bar-line go" title="Go: 132"><span class="bar" style="--w: 64.2%"></span><span>132</span></div>
      <div class="bar-line cpp" title="C++: 132"><span class="bar" style="--w: 64.4%"></span><span>132</span></div>
      <div class="bar-line rust" title="Rust: 144"><span class="bar" style="--w: 70.0%"></span><span>144</span></div>
      <div class="bar-line blood" title="Blood: 138"><span class="bar" style="--w: 67.0%"></span><span>138</span></div>
    </div>
  </div>
  <div class="bar-group"><span>100 KB file</span>
    <div>
      <div class="bar-line go" title="Go: 19,797"><span class="bar" style="--w: 56.7%"></span><span>19,797</span></div>
      <div class="bar-line cpp" title="C++: 14,076"><span class="bar" style="--w: 40.3%"></span><span>14,076</span></div>
      <div class="bar-line rust" title="Rust: 23,573"><span class="bar" style="--w: 67.6%"></span><span>23,573</span></div>
      <div class="bar-line blood" title="Blood: 24,424"><span class="bar" style="--w: 70.0%"></span><span>24,424</span></div>
    </div>
  </div>
  <div class="bar-group"><span>Mixed</span>
    <div>
      <div class="bar-line go" title="Go: 25,507"><span class="bar" style="--w: 44.1%"></span><span>25,507</span></div>
      <div class="bar-line cpp" title="C++: 35,754"><span class="bar" style="--w: 61.9%"></span><span>35,754</span></div>
      <div class="bar-line rust" title="Rust: 40,460"><span class="bar" style="--w: 70.0%"></span><span>40,460</span></div>
      <div class="bar-line blood" title="Blood: 10,714"><span class="bar" style="--w: 18.5%"></span><span>10,714</span></div>
    </div>
  </div>
</figure>

Rust and C++ come out ahead on reads and writes. Rust is faster than C++ at reading one record and at filtering. On lists, creates and the mix, their results overlapped from one round to the next, so I can't tell them apart.

Go is behind them on all of those. One difference is SQLite. Go uses a version of it that was translated from C to Go, and the other three use the original C code. I didn't measure how much of the gap comes from that.

For file downloads, Rust and Blood are level and C++ is the slowest. Password logins are about the same everywhere. A login spends nearly all of its time on the password hash, and that's supposed to be slow.

### Memory

<figure id="memory" class="bar-chart">
  <figcaption>
    <span class="bar-key go">Go</span>
    <span class="bar-key cpp">C++</span>
    <span class="bar-key rust">Rust</span>
    <span class="bar-key blood">Blood</span>
  </figcaption>
  <div class="bar-group"><span>At rest</span>
    <div>
      <div class="bar-line go" title="Go: 13.8 MB"><span class="bar" style="--w: 61.1%"></span><span>13.8 MB</span></div>
      <div class="bar-line cpp" title="C++: 4.7 MB"><span class="bar" style="--w: 20.9%"></span><span>4.7 MB</span></div>
      <div class="bar-line rust" title="Rust: 5.8 MB"><span class="bar" style="--w: 25.8%"></span><span>5.8 MB</span></div>
      <div class="bar-line blood" title="Blood: 15.8 MB"><span class="bar" style="--w: 70.0%"></span><span>15.8 MB</span></div>
    </div>
  </div>
  <div class="bar-group"><span>Everyday requests</span>
    <div>
      <div class="bar-line go" title="Go: 1,770 MB"><span class="bar" style="--w: 70.0%"></span><span>1,770 MB</span></div>
      <div class="bar-line cpp" title="C++: 1,493 MB"><span class="bar" style="--w: 59.0%"></span><span>1,493 MB</span></div>
      <div class="bar-line rust" title="Rust: 1,249 MB"><span class="bar" style="--w: 49.4%"></span><span>1,249 MB</span></div>
      <div class="bar-line blood" title="Blood: 140 MB"><span class="bar" style="--w: 5.5%"></span><span>140 MB</span></div>
    </div>
  </div>
  <div class="bar-group"><span>Scanning 100,000 records</span>
    <div>
      <div class="bar-line go" title="Go: 8,967 MB"><span class="bar" style="--w: 59.0%"></span><span>8,967 MB</span></div>
      <div class="bar-line cpp" title="C++: 10,639 MB"><span class="bar" style="--w: 70.0%"></span><span>10,639 MB</span></div>
      <div class="bar-line rust" title="Rust: 10,629 MB"><span class="bar" style="--w: 69.9%"></span><span>10,629 MB</span></div>
      <div class="bar-line blood" title="Blood: 60.5 MB"><span class="bar" style="--w: 0.4%"></span><span>60.5 MB</span></div>
    </div>
  </div>
</figure>

With nobody connected, C++ and Rust use the least, and Blood uses a little more than Go. That turns around once requests come in.

The last row is an extreme case. Up to 256 clients each read through a collection of 100,000 records at the same time. The other three used between 9 and 11 GB, and Blood used 60 MB.

All four use the same SQLite settings, and each database connection can keep up to 32 MB of data in memory. Go, C++ and Rust open many connections so that many reads can run at once. Blood does its reads on one thread.

### Why Blood reads more slowly

This is the list of 100 records again, with the processor time each request took and the number of cores each program kept busy:

<figure id="cpu" class="bar-chart">
  <figcaption>
    <span class="bar-key go">Go</span>
    <span class="bar-key cpp">C++</span>
    <span class="bar-key rust">Rust</span>
    <span class="bar-key blood">Blood</span>
  </figcaption>
  <div class="bar-group"><span>CPU time for each request</span>
    <div>
      <div class="bar-line go" title="Go: 1,104 µs"><span class="bar" style="--w: 70.0%"></span><span>1,104 µs</span></div>
      <div class="bar-line cpp" title="C++: 351 µs"><span class="bar" style="--w: 22.3%"></span><span>351 µs</span></div>
      <div class="bar-line rust" title="Rust: 342 µs"><span class="bar" style="--w: 21.7%"></span><span>342 µs</span></div>
      <div class="bar-line blood" title="Blood: 317 µs"><span class="bar" style="--w: 20.1%"></span><span>317 µs</span></div>
    </div>
  </div>
  <div class="bar-group"><span>Cores in use</span>
    <div>
      <div class="bar-line go" title="Go: 7.2"><span class="bar" style="--w: 67.4%"></span><span>7.2</span></div>
      <div class="bar-line cpp" title="C++: 6.9"><span class="bar" style="--w: 64.9%"></span><span>6.9</span></div>
      <div class="bar-line rust" title="Rust: 7.5"><span class="bar" style="--w: 70.0%"></span><span>7.5</span></div>
      <div class="bar-line blood" title="Blood: 1.3"><span class="bar" style="--w: 11.9%"></span><span>1.3</span></div>
    </div>
  </div>
</figure>

A request costs Blood a little less processor time than it costs C++ and Rust. It just has one core working on reads, and the others have seven.

More cores don't always help that much. When 32 clients filter 100,000 records, C++ answers 41 requests per second with nine cores, and Blood answers 23 with one. A single filter takes 45 ms of processor time in both. When C++ runs many of them at once they slow each other down, and each one takes about five times as long.

Blood also changes how it works when an app has JavaScript hooks. Every request then goes to a group of workers, one for each core. This is reading one record, without hooks and with a hooks file loaded:

<figure id="hooks" class="bar-chart">
  <figcaption>
    <span class="bar-key go">Go</span>
    <span class="bar-key cpp">C++</span>
    <span class="bar-key rust">Rust</span>
    <span class="bar-key blood">Blood</span>
  </figcaption>
  <div class="bar-group"><span>No hooks</span>
    <div>
      <div class="bar-line go" title="Go: 36,481"><span class="bar" style="--w: 45.6%"></span><span>36,481</span></div>
      <div class="bar-line cpp" title="C++: 44,462"><span class="bar" style="--w: 55.5%"></span><span>44,462</span></div>
      <div class="bar-line rust" title="Rust: 56,048"><span class="bar" style="--w: 70.0%"></span><span>56,048</span></div>
      <div class="bar-line blood" title="Blood: 10,212"><span class="bar" style="--w: 12.8%"></span><span>10,212</span></div>
    </div>
  </div>
  <div class="bar-group"><span>Hooks loaded</span>
    <div>
      <div class="bar-line go" title="Go: 35,690"><span class="bar" style="--w: 43.5%"></span><span>35,690</span></div>
      <div class="bar-line cpp" title="C++: 45,483"><span class="bar" style="--w: 55.4%"></span><span>45,483</span></div>
      <div class="bar-line rust" title="Rust: 57,475"><span class="bar" style="--w: 70.0%"></span><span>57,475</span></div>
      <div class="bar-line blood" title="Blood: 34,829"><span class="bar" style="--w: 42.4%"></span><span>34,829</span></div>
    </div>
  </div>
</figure>

Blood went from 10,200 requests per second to 34,800, which is level with Go. Its memory went up too, from 108 MB to 311 MB in that test.

### Realtime

I had 500 clients listening to one collection, and saved 800 records one after the other:

<figure id="realtime" class="bar-chart">
  <figcaption>
    <span class="bar-key go">Go</span>
    <span class="bar-key cpp">C++</span>
    <span class="bar-key rust">Rust</span>
    <span class="bar-key blood">Blood</span>
  </figcaption>
  <div class="bar-group"><span>Messages per second</span>
    <div>
      <div class="bar-line go" title="Go: 143,656"><span class="bar" style="--w: 51.1%"></span><span>143,656</span></div>
      <div class="bar-line cpp" title="C++: 196,848"><span class="bar" style="--w: 70.0%"></span><span>196,848</span></div>
      <div class="bar-line rust" title="Rust: 166,088"><span class="bar" style="--w: 59.1%"></span><span>166,088</span></div>
      <div class="bar-line blood" title="Blood: 14,979"><span class="bar" style="--w: 5.3%"></span><span>14,979</span></div>
    </div>
  </div>
  <div class="bar-group"><span>CPU time for each message</span>
    <div>
      <div class="bar-line go" title="Go: 30 µs"><span class="bar" style="--w: 25.2%"></span><span>30 µs</span></div>
      <div class="bar-line cpp" title="C++: 6 µs"><span class="bar" style="--w: 4.9%"></span><span>6 µs</span></div>
      <div class="bar-line rust" title="Rust: 15 µs"><span class="bar" style="--w: 12.3%"></span><span>15 µs</span></div>
      <div class="bar-line blood" title="Blood: 83 µs"><span class="bar" style="--w: 70.0%"></span><span>83 µs</span></div>
    </div>
  </div>
</figure>

For every message it sends, Blood copies the whole list of connected clients to find the right one. With 500 clients that's 250,000 copies for each saved record, and it grows quickly with more clients.

### Program size

| | Go | C++ | Rust | Blood |
|---|---|---|---|---|
| Release build | 32.5 MB | 15.5 MB | 16.2 MB | 12.5 MB |
| Start to first answer | 21 ms | 16 ms | 12 ms | 59 ms |
| HTTPS built in | yes | no | yes | no |

All four include SQLite, a JavaScript engine and the dashboard. The C++ and Blood ports need a proxy in front of them for HTTPS, so part of their smaller size is that missing piece.

The different sizes for Go turned out to be different programs. One was built with its debugging information left in, which makes it 45.6 MB. Another one was PocketOne, which comes with its extensions and is 66.5 MB.

### How I tested

I ran everything on my laptop, an M1 Max with 10 cores and 64 GB of memory. The program that sends the requests ran on the same machine, so it took some of the processor away from the servers. I only started a measurement when the other programs on my Mac were using less than two cores.

I ran five rounds, and each round started with a different program. The numbers here are the middle result of the five.

All four had copies of the same data, the same SQLite version and settings, and the same password hash strength. Before measuring, I sent 1,144 requests to each one and compared the answers with Go's. They all matched, and none of the four gave a wrong answer or lost a record during the test.

There is one difference I didn't even out. PocketBase writes a log line for each request, and when Blood gets this busy it throws some of them away. It dropped between a quarter and a third of them, which saves it some work.

The three ports are experiments, and I'm not publishing them.
