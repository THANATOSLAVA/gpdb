#Simple benchmark gohttp VS fasthttp

First, we need to take a review of the fasthttp benchmark code, I think the result is persuasive (although 
the request receiving and response sending is a mock one, the http handler's time/memory consumption can not
tell lie)

Below is the simple benchmark result, I put wrk and http server on same physical server(40 CPU cores),
I think 10 times diff for production environment is not very easy to trigger.
###go http benchmark
```bash
$../wrk/wrk -t15 -c200 -d10s http://127.0.0.1:8080
Running 10s test @ http://127.0.0.1:8080
  15 threads and 200 connections
  Thread Stats   Avg      Stdev     Max   +/- Stdev
    Latency     1.73ms    2.31ms  47.24ms   87.00%
    Req/Sec    12.00k     1.51k   19.30k    79.97%
  1800849 requests in 10.10s, 17.00GB read
Requests/sec: 178300.73
Transfer/sec:      1.68GB
```

###fast http benchmark
```bash
../wrk/wrk -t15 -c200 -d10s http://127.0.0.1:8081
Running 10s test @ http://127.0.0.1:8081
  15 threads and 200 connections
  Thread Stats   Avg      Stdev     Max   +/- Stdev
    Latency   300.48us  485.13us  18.95ms   96.48%
    Req/Sec    39.87k     1.84k   48.08k    74.24%
  5993792 requests in 10.10s, 56.59GB read
Requests/sec: 593270.24
Transfer/sec:      5.60GB

Anyway, we can introduce fasthttp now~


