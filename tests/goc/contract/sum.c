long sum(const long *p, unsigned long n) {
  long total = 0;
  for (unsigned long i = 0; i < n; i++) total += p[i];
  return total;
}
