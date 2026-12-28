---
title: "BloodBase"
description: I ported PocketBase to Blood in 9 hours and then optimized it. It answers more requests than PocketBase in most of my tests, and it uses less memory. I also compared it with ports to C++ and Rust.
date: 2026-12-27T22:14:56-08:00
author: Ben Allfree
tags: performance, benchmarks
image: /blog/img/pocketbase-in-go-cpp-rust-and-blood-social.png
---

With all the talk today about [https://blood-lang.org/](https://blood-lang.org/), I decided to see what PocketBase would be like written in Blood. I'm not sure which is more impressive: porting PocketBase to Blood in 9 hours or the fact that it's faster and uses less memory.

I also have ports of PocketBase to C++ and Rust. Each one came with its own benchmark, and the numbers didn't agree with each other. So I built all of them the same way and ran them through one test. The Go numbers are for PocketBase 0.43.3 itself, not PocketOne.

The first version of the Blood port was the slowest of the four in most tests. I used the results to find out why, changed it, and ran the same test again. The charts show Blood before and after.

<figure id="memory-and-speed" class="line-chart">
  <figcaption>Memory and speed of each program</figcaption>
  <svg viewBox="0 0 720 390" role="img" aria-label="Go: 1,770 MB and 25,507 requests per second, C++: 1,493 MB and 35,754 requests per second, Rust: 1,249 MB and 40,460 requests per second, Blood before: 140 MB and 10,714 requests per second, Blood after: 346 MB and 44,153 requests per second">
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
    <g class="before"><polyline points="106.7,263.6 172.5,56.2"/></g>
    <g class="after"><circle cx="626.5" cy="171.9" r="7"/><text class="name" x="640.5" y="176.9" text-anchor="start">Go</text><circle class="hit" cx="626.5" cy="171.9" r="20"><title>Go: 1,770 MB, 25,507 requests per second</title></circle></g>
    <g class="after"><circle cx="538.1" cy="108.3" r="7"/><text class="name" x="552.1" y="113.3" text-anchor="start">C++</text><circle class="hit" cx="538.1" cy="108.3" r="20"><title>C++: 1,493 MB, 35,754 requests per second</title></circle></g>
    <g class="after"><circle cx="460.5" cy="79.1" r="7"/><text class="name" x="446.5" y="84.1" text-anchor="end">Rust</text><circle class="hit" cx="460.5" cy="79.1" r="20"><title>Rust: 1,249 MB, 40,460 requests per second</title></circle></g>
    <g class="before"><circle cx="106.7" cy="263.6" r="7"/><text class="name" x="120.7" y="268.6" text-anchor="start">Blood before</text><circle class="hit" cx="106.7" cy="263.6" r="20"><title>Blood before: 140 MB, 10,714 requests per second</title></circle></g>
    <g class="after"><circle cx="172.5" cy="56.2" r="7"/><text class="name" x="186.5" y="61.2" text-anchor="start">Blood after</text><circle class="hit" cx="172.5" cy="56.2" r="20"><title>Blood after: 346 MB, 44,153 requests per second</title></circle></g>
  </svg>
  <details><summary>The numbers</summary><table><thead><tr><th></th><th>Highest memory</th><th>Requests per second</th></tr></thead><tbody><tr><td>Go</td><td>1,770 MB</td><td>25,507</td></tr><tr><td>C++</td><td>1,493 MB</td><td>35,754</td></tr><tr><td>Rust</td><td>1,249 MB</td><td>40,460</td></tr><tr><td>Blood before</td><td>140 MB</td><td>10,714</td></tr><tr><td>Blood after</td><td>346 MB</td><td>44,153</td></tr></tbody></table></details>
</figure>

The speed here is a mix of reads and writes from 32 clients. The memory is the most each program used during the whole set of everyday requests, with up to 256 clients.

Blood went from 10,700 requests per second to 44,200, and its memory went from 140 MB to 346 MB. PocketBase in Go answered 25,500 requests per second with 1,770 MB. Rust is the closest to Blood in speed. Their results overlapped from one round to the next, so I can't tell them apart there, but Rust used 1,249 MB.

### Speed

These are requests per second with 32 clients. Each row has its own scale:

<figure id="speed" class="bar-chart">
  <figcaption>
    <span class="bar-key go">Go</span>
    <span class="bar-key cpp">C++</span>
    <span class="bar-key rust">Rust</span>
    <span class="bar-key blood before">Blood before</span>
    <span class="bar-key blood">Blood after</span>
  </figcaption>
  <div class="bar-group"><span>Read one record</span>
    <div>
      <div class="bar-line go" title="Go: 36,481"><span class="bar" style="--w: 45.4%"></span><span>36,481</span></div>
      <div class="bar-line cpp" title="C++: 44,462"><span class="bar" style="--w: 55.3%"></span><span>44,462</span></div>
      <div class="bar-line rust" title="Rust: 56,048"><span class="bar" style="--w: 69.7%"></span><span>56,048</span></div>
      <div class="bar-line blood before" title="Blood before: 10,212"><span class="bar" style="--w: 12.7%"></span><span>10,212</span></div>
      <div class="bar-line blood" title="Blood after: 56,288"><span class="bar" style="--w: 70.0%"></span><span>56,288</span></div>
    </div>
  </div>
  <div class="bar-group"><span>List 100 records</span>
    <div>
      <div class="bar-line go" title="Go: 6,730"><span class="bar" style="--w: 21.3%"></span><span>6,730</span></div>
      <div class="bar-line cpp" title="C++: 20,170"><span class="bar" style="--w: 63.8%"></span><span>20,170</span></div>
      <div class="bar-line rust" title="Rust: 22,138"><span class="bar" style="--w: 70.0%"></span><span>22,138</span></div>
      <div class="bar-line blood before" title="Blood before: 4,054"><span class="bar" style="--w: 12.8%"></span><span>4,054</span></div>
      <div class="bar-line blood" title="Blood after: 22,033"><span class="bar" style="--w: 69.7%"></span><span>22,033</span></div>
    </div>
  </div>
  <div class="bar-group"><span>Filter and sort</span>
    <div>
      <div class="bar-line go" title="Go: 6,280"><span class="bar" style="--w: 16.7%"></span><span>6,280</span></div>
      <div class="bar-line cpp" title="C++: 17,201"><span class="bar" style="--w: 45.9%"></span><span>17,201</span></div>
      <div class="bar-line rust" title="Rust: 23,115"><span class="bar" style="--w: 61.6%"></span><span>23,115</span></div>
      <div class="bar-line blood before" title="Blood before: 4,878"><span class="bar" style="--w: 13.0%"></span><span>4,878</span></div>
      <div class="bar-line blood" title="Blood after: 26,260"><span class="bar" style="--w: 70.0%"></span><span>26,260</span></div>
    </div>
  </div>
  <div class="bar-group"><span>Create</span>
    <div>
      <div class="bar-line go" title="Go: 10,637"><span class="bar" style="--w: 47.3%"></span><span>10,637</span></div>
      <div class="bar-line cpp" title="C++: 15,729"><span class="bar" style="--w: 70.0%"></span><span>15,729</span></div>
      <div class="bar-line rust" title="Rust: 15,411"><span class="bar" style="--w: 68.6%"></span><span>15,411</span></div>
      <div class="bar-line blood before" title="Blood before: 8,444"><span class="bar" style="--w: 37.6%"></span><span>8,444</span></div>
      <div class="bar-line blood" title="Blood after: 15,473"><span class="bar" style="--w: 68.9%"></span><span>15,473</span></div>
    </div>
  </div>
  <div class="bar-group"><span>Password login</span>
    <div>
      <div class="bar-line go" title="Go: 132"><span class="bar" style="--w: 64.2%"></span><span>132</span></div>
      <div class="bar-line cpp" title="C++: 132"><span class="bar" style="--w: 64.4%"></span><span>132</span></div>
      <div class="bar-line rust" title="Rust: 144"><span class="bar" style="--w: 70.0%"></span><span>144</span></div>
      <div class="bar-line blood before" title="Blood before: 138"><span class="bar" style="--w: 67.0%"></span><span>138</span></div>
      <div class="bar-line blood" title="Blood after: 134"><span class="bar" style="--w: 65.1%"></span><span>134</span></div>
    </div>
  </div>
  <div class="bar-group"><span>100 KB file</span>
    <div>
      <div class="bar-line go" title="Go: 19,797"><span class="bar" style="--w: 56.7%"></span><span>19,797</span></div>
      <div class="bar-line cpp" title="C++: 14,076"><span class="bar" style="--w: 40.3%"></span><span>14,076</span></div>
      <div class="bar-line rust" title="Rust: 23,573"><span class="bar" style="--w: 67.6%"></span><span>23,573</span></div>
      <div class="bar-line blood before" title="Blood before: 24,424"><span class="bar" style="--w: 70.0%"></span><span>24,424</span></div>
      <div class="bar-line blood" title="Blood after: 24,001"><span class="bar" style="--w: 68.8%"></span><span>24,001</span></div>
    </div>
  </div>
  <div class="bar-group"><span>Mixed</span>
    <div>
      <div class="bar-line go" title="Go: 25,507"><span class="bar" style="--w: 40.4%"></span><span>25,507</span></div>
      <div class="bar-line cpp" title="C++: 35,754"><span class="bar" style="--w: 56.7%"></span><span>35,754</span></div>
      <div class="bar-line rust" title="Rust: 40,460"><span class="bar" style="--w: 64.1%"></span><span>40,460</span></div>
      <div class="bar-line blood before" title="Blood before: 10,714"><span class="bar" style="--w: 17.0%"></span><span>10,714</span></div>
      <div class="bar-line blood" title="Blood after: 44,153"><span class="bar" style="--w: 70.0%"></span><span>44,153</span></div>
    </div>
  </div>
</figure>

Compared with Go, Blood now answers about 1.5 times as many requests for a single record, 3 times as many lists and 4 times as many filters. It also creates about 1.5 times as many records.

Blood and Rust are level on single records, lists and creates, and Blood is ahead on filtering. C++ is level with both of them on lists and creates. Updating a record isn't in the chart, and Blood does less well there. Rust did 15,100 updates per second, C++ 14,300, Blood 12,900 and Go 8,700.

One difference between Go and the others is SQLite. Go uses a version of it that was translated from C to Go, and the other three use the original C code. I didn't measure how much of the gap comes from that.

For file downloads, Rust and Blood are level and C++ is the slowest. Password logins are about the same everywhere. A login spends nearly all of its time on the password hash, and that's supposed to be slow.

### Memory

<figure id="memory" class="bar-chart">
  <figcaption>
    <span class="bar-key go">Go</span>
    <span class="bar-key cpp">C++</span>
    <span class="bar-key rust">Rust</span>
    <span class="bar-key blood before">Blood before</span>
    <span class="bar-key blood">Blood after</span>
  </figcaption>
  <div class="bar-group"><span>At rest</span>
    <div>
      <div class="bar-line go" title="Go: 13.8 MB"><span class="bar" style="--w: 59.0%"></span><span>13.8 MB</span></div>
      <div class="bar-line cpp" title="C++: 4.7 MB"><span class="bar" style="--w: 20.2%"></span><span>4.7 MB</span></div>
      <div class="bar-line rust" title="Rust: 5.8 MB"><span class="bar" style="--w: 24.9%"></span><span>5.8 MB</span></div>
      <div class="bar-line blood before" title="Blood before: 15.8 MB"><span class="bar" style="--w: 67.6%"></span><span>15.8 MB</span></div>
      <div class="bar-line blood" title="Blood after: 16.3 MB"><span class="bar" style="--w: 70.0%"></span><span>16.3 MB</span></div>
    </div>
  </div>
  <div class="bar-group"><span>Everyday requests</span>
    <div>
      <div class="bar-line go" title="Go: 1,770 MB"><span class="bar" style="--w: 70.0%"></span><span>1,770 MB</span></div>
      <div class="bar-line cpp" title="C++: 1,493 MB"><span class="bar" style="--w: 59.0%"></span><span>1,493 MB</span></div>
      <div class="bar-line rust" title="Rust: 1,249 MB"><span class="bar" style="--w: 49.4%"></span><span>1,249 MB</span></div>
      <div class="bar-line blood before" title="Blood before: 140 MB"><span class="bar" style="--w: 5.5%"></span><span>140 MB</span></div>
      <div class="bar-line blood" title="Blood after: 346 MB"><span class="bar" style="--w: 13.7%"></span><span>346 MB</span></div>
    </div>
  </div>
  <div class="bar-group"><span>Scanning 100,000 records</span>
    <div>
      <div class="bar-line go" title="Go: 8,967 MB"><span class="bar" style="--w: 59.0%"></span><span>8,967 MB</span></div>
      <div class="bar-line cpp" title="C++: 10,639 MB"><span class="bar" style="--w: 70.0%"></span><span>10,639 MB</span></div>
      <div class="bar-line rust" title="Rust: 10,629 MB"><span class="bar" style="--w: 69.9%"></span><span>10,629 MB</span></div>
      <div class="bar-line blood before" title="Blood before: 60.5 MB"><span class="bar" style="--w: 0.4%"></span><span>60.5 MB</span></div>
      <div class="bar-line blood" title="Blood after: 447 MB"><span class="bar" style="--w: 2.9%"></span><span>447 MB</span></div>
    </div>
  </div>
</figure>

With nobody connected, C++ and Rust use the least, and Blood uses a little more than Go. That turns around once requests come in.

The last row is an extreme case. Up to 256 clients each read through a collection of 100,000 records at the same time. Go, C++ and Rust used between 9 and 11 GB. Blood used 60 MB before I optimized it, and it uses 447 MB now.

All of them use the same SQLite settings, and each database connection can keep up to 32 MB of data in memory. Go, C++ and Rust open many connections so that many reads can run at once. Blood has one for each core and one more for writing, so its memory was the same with 32 clients and with 256.

### What I changed in Blood

The first version did all its reads on one thread. This is the list of 100 records again, with the processor time each request took and the number of cores each program kept busy:

<figure id="cpu" class="bar-chart">
  <figcaption>
    <span class="bar-key go">Go</span>
    <span class="bar-key cpp">C++</span>
    <span class="bar-key rust">Rust</span>
    <span class="bar-key blood before">Blood before</span>
    <span class="bar-key blood">Blood after</span>
  </figcaption>
  <div class="bar-group"><span>CPU time for each request</span>
    <div>
      <div class="bar-line go" title="Go: 1,104 µs"><span class="bar" style="--w: 70.0%"></span><span>1,104 µs</span></div>
      <div class="bar-line cpp" title="C++: 351 µs"><span class="bar" style="--w: 22.3%"></span><span>351 µs</span></div>
      <div class="bar-line rust" title="Rust: 342 µs"><span class="bar" style="--w: 21.7%"></span><span>342 µs</span></div>
      <div class="bar-line blood before" title="Blood before: 317 µs"><span class="bar" style="--w: 20.1%"></span><span>317 µs</span></div>
      <div class="bar-line blood" title="Blood after: 368 µs"><span class="bar" style="--w: 23.3%"></span><span>368 µs</span></div>
    </div>
  </div>
  <div class="bar-group"><span>Cores in use</span>
    <div>
      <div class="bar-line go" title="Go: 7.2"><span class="bar" style="--w: 64.4%"></span><span>7.2</span></div>
      <div class="bar-line cpp" title="C++: 6.9"><span class="bar" style="--w: 62.1%"></span><span>6.9</span></div>
      <div class="bar-line rust" title="Rust: 7.5"><span class="bar" style="--w: 66.9%"></span><span>7.5</span></div>
      <div class="bar-line blood before" title="Blood before: 1.3"><span class="bar" style="--w: 11.3%"></span><span>1.3</span></div>
      <div class="bar-line blood" title="Blood after: 7.8"><span class="bar" style="--w: 70.0%"></span><span>7.8</span></div>
    </div>
  </div>
</figure>

A request already cost Blood a little less processor time than it cost C++ and Rust. It just had one core working on reads, and the others had seven. Now Blood reads on every core.

That made filtering slower per request at first. In a short test while I was working on it, a filter went from 280 µs of processor time to 1,424 µs. SQLite counts how much memory it uses, and all the threads were waiting for their turn at that counter. I turned the counting off, and a filter went down to 310 µs.

Reading a single record was slow for a different reason. Blood copied the definitions of all the collections for every request, and SQLite parsed the same queries again each time. Now Blood doesn't make that copy, and it keeps its queries ready to run again. A read went from 172 µs to 66 µs.

For writes, each thread used its own connection, and they took turns. Each write made all the other connections read their data from the file again. Now the writes share one connection, and creating a record went from 282 µs to 170 µs.

More cores don't always help that much. When 32 clients filter 100,000 records, Blood went from 23 requests per second to 40, and it uses eight cores for that where it used one. The filters slow each other down, and each one takes about five times as much processor time as it did alone. C++ and Rust do the same.

### JavaScript hooks

I ran three tests with a hooks file loaded. The first one reads a record without running any JavaScript, the second one runs a query from a JavaScript route, and the third one creates a record that a hook changes first:

<figure id="hooks" class="bar-chart">
  <figcaption>
    <span class="bar-key go">Go</span>
    <span class="bar-key cpp">C++</span>
    <span class="bar-key rust">Rust</span>
    <span class="bar-key blood before">Blood before</span>
    <span class="bar-key blood">Blood after</span>
  </figcaption>
  <div class="bar-group"><span>Read with hooks loaded</span>
    <div>
      <div class="bar-line go" title="Go: 35,690"><span class="bar" style="--w: 41.2%"></span><span>35,690</span></div>
      <div class="bar-line cpp" title="C++: 45,483"><span class="bar" style="--w: 52.5%"></span><span>45,483</span></div>
      <div class="bar-line rust" title="Rust: 57,475"><span class="bar" style="--w: 66.3%"></span><span>57,475</span></div>
      <div class="bar-line blood before" title="Blood before: 34,829"><span class="bar" style="--w: 40.2%"></span><span>34,829</span></div>
      <div class="bar-line blood" title="Blood after: 60,646"><span class="bar" style="--w: 70.0%"></span><span>60,646</span></div>
    </div>
  </div>
  <div class="bar-group"><span>Query from JavaScript</span>
    <div>
      <div class="bar-line go" title="Go: 43,458"><span class="bar" style="--w: 60.5%"></span><span>43,458</span></div>
      <div class="bar-line cpp" title="C++: 47,342"><span class="bar" style="--w: 65.9%"></span><span>47,342</span></div>
      <div class="bar-line rust" title="Rust: 50,299"><span class="bar" style="--w: 70.0%"></span><span>50,299</span></div>
      <div class="bar-line blood before" title="Blood before: 41,682"><span class="bar" style="--w: 58.0%"></span><span>41,682</span></div>
      <div class="bar-line blood" title="Blood after: 39,485"><span class="bar" style="--w: 55.0%"></span><span>39,485</span></div>
    </div>
  </div>
  <div class="bar-group"><span>Create through a hook</span>
    <div>
      <div class="bar-line go" title="Go: 8,350"><span class="bar" style="--w: 38.8%"></span><span>8,350</span></div>
      <div class="bar-line cpp" title="C++: 15,057"><span class="bar" style="--w: 70.0%"></span><span>15,057</span></div>
      <div class="bar-line rust" title="Rust: 12,961"><span class="bar" style="--w: 60.3%"></span><span>12,961</span></div>
      <div class="bar-line blood before" title="Blood before: 6,302"><span class="bar" style="--w: 29.3%"></span><span>6,302</span></div>
      <div class="bar-line blood" title="Blood after: 9,030"><span class="bar" style="--w: 42.0%"></span><span>9,030</span></div>
    </div>
  </div>
</figure>

Reading a record is as fast with hooks loaded as without them. When the JavaScript has work to do, Blood is close to Go, and C++ and Rust are ahead of both. I didn't optimize that part.

### Realtime

I had 500 clients listening to one collection, and saved 800 records one after the other:

<figure id="realtime" class="bar-chart">
  <figcaption>
    <span class="bar-key go">Go</span>
    <span class="bar-key cpp">C++</span>
    <span class="bar-key rust">Rust</span>
    <span class="bar-key blood before">Blood before</span>
    <span class="bar-key blood">Blood after</span>
  </figcaption>
  <div class="bar-group"><span>Messages per second</span>
    <div>
      <div class="bar-line go" title="Go: 143,656"><span class="bar" style="--w: 51.1%"></span><span>143,656</span></div>
      <div class="bar-line cpp" title="C++: 196,848"><span class="bar" style="--w: 70.0%"></span><span>196,848</span></div>
      <div class="bar-line rust" title="Rust: 166,088"><span class="bar" style="--w: 59.1%"></span><span>166,088</span></div>
      <div class="bar-line blood before" title="Blood before: 14,979"><span class="bar" style="--w: 5.3%"></span><span>14,979</span></div>
      <div class="bar-line blood" title="Blood after: 159,492"><span class="bar" style="--w: 56.7%"></span><span>159,492</span></div>
    </div>
  </div>
  <div class="bar-group"><span>CPU time for each message</span>
    <div>
      <div class="bar-line go" title="Go: 30 µs"><span class="bar" style="--w: 25.2%"></span><span>30 µs</span></div>
      <div class="bar-line cpp" title="C++: 6 µs"><span class="bar" style="--w: 4.9%"></span><span>6 µs</span></div>
      <div class="bar-line rust" title="Rust: 15 µs"><span class="bar" style="--w: 12.3%"></span><span>15 µs</span></div>
      <div class="bar-line blood before" title="Blood before: 83 µs"><span class="bar" style="--w: 70.0%"></span><span>83 µs</span></div>
      <div class="bar-line blood" title="Blood after: 7 µs"><span class="bar" style="--w: 5.5%"></span><span>7 µs</span></div>
    </div>
  </div>
</figure>

For every message it sent, the first version of Blood copied the whole list of connected clients to find the right one. With 500 clients that's 250,000 copies for each saved record. Now it looks up the one client it needs. It went from 15,000 messages per second to 159,500, which is level with Rust. C++ is still the fastest at 196,800.

### Program size

| | Go | C++ | Rust | Blood |
|---|---|---|---|---|
| Release build | 32.5 MB | 15.5 MB | 16.2 MB | 12.5 MB |
| Start to first answer | 21 ms | 16 ms | 12 ms | 61 ms |
| HTTPS built in | yes | no | yes | no |

All four include SQLite, a JavaScript engine and the dashboard. The C++ and Blood ports need a proxy in front of them for HTTPS, so part of their smaller size is that missing piece.

My earlier benchmarks had different sizes for Go, and it turned out they were for different programs. One was built with its debugging information left in, which makes it 45.6 MB. Another one was PocketOne, which comes with its extensions and is 66.5 MB.

### How I tested

I ran everything on my laptop, an M1 Max with 10 cores and 64 GB of memory. The program that sends the requests ran on the same machine, so it took some of the processor away from the servers. I only started a measurement when the other programs on my Mac were using less than two cores.

I ran five rounds of the first test, and each round started with a different program. The numbers here are the middle result of the five.

I tested the optimized Blood later the same evening, for four rounds, and didn't run the others again. Both times I also measured a small server that always sends the same answer. Its results were within 5% of each other, so the two tests can be compared.

All of them had copies of the same data, the same SQLite version and settings, and the same password hash strength. Before measuring, I sent 1,144 requests to each one and compared the answers with Go's. They all matched, and none of them gave a wrong answer during the test.

There is one difference I didn't even out. PocketBase writes a log line for each request, and when Blood gets this busy it throws some of them away, which saves it some work. The first version dropped between a quarter and a third of them in this test. The optimized one still dropped about a fifth when I checked it at full speed.

The three ports are experiments, and I'm not publishing them.
