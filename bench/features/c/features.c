// The C version of features_test.goc, where C has an equivalent: generics
// are the plain function, ?T is -1, an interface is a function pointer.
#include "../../cbench.h"

enum { SIZE = 4096 };
static long* xs;

static long sum_ints(const long* v, long n) {
  long s = 0;
  for (long i = 0; i < n; i++) s += v[i];
  return s;
}

static long find(const long* v, long n, long want) {
  for (long i = 0; i < n; i++)
    if (v[i] == want) return i;
  return -1;
}

typedef struct Rect {
  double w, h;
} Rect;
static double rect_area(const void* r) {
  const Rect* p = r;
  return p->w * p->h;
}
typedef struct Shape {
  const void* self;
  double (*area)(const void*);
} Shape;
static double total_area(Shape s, long n) {
  double t = 0;
  for (long i = 0; i < n; i++) t += s.area(s.self);
  return t;
}

typedef struct Point {
  double x, y, z;
} Point;
static double dist2(Point a, Point b) {
  double dx = a.x - b.x, dy = a.y - b.y, dz = a.z - b.z;
  return dx * dx + dy * dy + dz * dz;
}

static void setup(void) {
  xs = malloc(SIZE * sizeof(long));
  for (long i = 0; i < SIZE; i++) xs[i] = (i * 7) % 101;
}

static void BenchmarkSumPlain(long n) {
  long t = 0;
  for (long i = 0; i < n; i++) t += sum_ints(xs, SIZE);
  bench_sink = (double)t;
}
static void BenchmarkSumGeneric(long n) { BenchmarkSumPlain(n); }
static void BenchmarkSumRange(long n) { BenchmarkSumPlain(n); }
/* An error code in place of a sentinel error. */
static long halve(long n, int* err) {
  if (n % 2 == 1) {
    *err = 1;
    return 0;
  }
  *err = 0;
  return n / 2;
}
static void BenchmarkSentinelError(long n) {
  long t = 0;
  for (long i = 0; i < n; i++) {
    int err;
    long v = halve(i, &err);
    if (err == 1) t++;
    t += v;
  }
  bench_sink = (double)t;
}
static void BenchmarkOptional(long n) {
  long t = 0;
  for (long i = 0; i < n; i++) t += find(xs, SIZE, 100 + i % 2);
  bench_sink = (double)t;
}
static void BenchmarkInterfaceCall(long n) {
  Rect r = {2, 3};
  Shape s = {&r, rect_area};
  double t = 0;
  for (long i = 0; i < n; i++) t += total_area(s, 100);
  bench_sink = t;
}
typedef struct {
  double r;
} Circle;
static double circle_area(const void* self) {
  const Circle* c = (const Circle*)self;
  return 3 * c->r * c->r;
}
static double mixed_area(const Shape* shapes, long n) {
  double t = 0;
  for (long i = 0; i < n; i++) t += shapes[i].area(shapes[i].self);
  return t;
}
static void BenchmarkInterfaceMixed(long n) {
  static Rect rects[50];
  static Circle circles[50];
  Shape shapes[100];
  for (int i = 0; i < 100; i++) {
    if (i % 2 == 0) {
      rects[i / 2] = (Rect){(double)i, 2};
      shapes[i] = (Shape){&rects[i / 2], rect_area};
    } else {
      circles[i / 2] = (Circle){(double)i};
      shapes[i] = (Shape){&circles[i / 2], circle_area};
    }
  }
  Shape* volatile vp = shapes;
  Shape* sp = vp;
  double t = 0;
  for (long i = 0; i < n; i++) t += mixed_area(sp, 100);
  bench_sink = t;
}
static void BenchmarkValueParams(long n) {
  Point p = {1, 2, 3};
  double t = 0;
  for (long i = 0; i < n; i++) {
    Point q = {(double)i, 0.5, -1};
    t += dist2(p, q);
  }
  bench_sink = t;
}
static void BenchmarkArrayLiteral(long n) {
  long t = 0;
  for (long i = 0; i < n; i++) {
    long w[4] = {i, i + 1, i + 2, i + 3};
    t += sum_ints(w, 4);
  }
  bench_sink = (double)t;
}

int main(int argc, char** argv) {
  bench_t benches[] = {{"BenchmarkSumPlain", BenchmarkSumPlain},
                       {"BenchmarkSumGeneric", BenchmarkSumGeneric},
                       {"BenchmarkSumRange", BenchmarkSumRange},
                       {"BenchmarkSentinelError", BenchmarkSentinelError},
                       {"BenchmarkOptional", BenchmarkOptional},
                       {"BenchmarkInterfaceCall", BenchmarkInterfaceCall},
                       {"BenchmarkInterfaceMixed", BenchmarkInterfaceMixed},
                       {"BenchmarkValueParams", BenchmarkValueParams},
                       {"BenchmarkArrayLiteral", BenchmarkArrayLiteral}};
  return bench_main(argc, argv, benches, 9, setup);
}
