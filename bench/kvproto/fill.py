# Writes RESP SET commands for workload B's keys (user:<id>, stats:<id>,
# id < 10000) to stdout, for `redis-cli --pipe`.
import sys
out = sys.stdout
for i in range(10000):
    for k, v in (("user:%d" % i, '{"id":%d,"name":"user%d","tier":"gold"}' % (i, i)),
                 ("stats:%d" % i, '{"visits":%d,"orders":%d}' % (i * 7 % 1000, i % 50))):
        out.write("*3\r\n$3\r\nSET\r\n$%d\r\n%s\r\n$%d\r\n%s\r\n" % (len(k), k, len(v), v))
