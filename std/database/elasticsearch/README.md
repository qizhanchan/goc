# database/elasticsearch

The Elasticsearch client: go-elasticsearch v9 for goc.

| Package | What it has | In Go |
|---|---|---|
| `elasticsearch` | `Client`: configuration, authentication, Cloud ID, product check | `elasticsearch.Client` |
| `elasticsearch/esapi` | the 595 endpoints, raw: you write and read the JSON | `esapi` |
| `elasticsearch/typed`, `typed/types` | 597 endpoints with a type for each request and response | `typedapi` |
| `elasticsearch/esutil` | `BulkIndexer`, `JSONReader` | `esutil` |
| `elasticsearch/transport` | node pool, retries, discovery, compression, metrics, loggers, interceptors, instrumentation | `elastictransport` |

```go
es, err := typed.NewClient(elasticsearch.Config{
	Addresses: Vec[string]{"https://localhost:9200"},
	APIKey:    os.Getenv("ELASTICSEARCH_API_KEY"),
	CACert:    move pem,
})
res, err := es.Search(ctx, typed.SearchRequest{
	Index: Vec[string]{"books"},
	Query: Box(types.Query{Match: map[string]types.MatchQuery{"title": {Query: "whale"}}}),
	Size:  10,
})
if typed.IsNotFound(err) { ... }
book, err := typed.Decode[Book](res.Hits.Hits[0].Source)
```

A client is a handle that any number of threads may share. Calls block; in an
`async` function, run them with `exec.Offload`.

## From Go

| Go | goc |
|---|---|
| `es.Search(es.Search.WithIndex("a"), es.Search.WithBody(r))` | `es.Search(ctx, esapi.SearchRequest{Index: Vec[string]{"a"}, Body: Box(r)})` |
| `es.Search().Index("a").Request(&search.Request{...}).Do(ctx)` | `es.Search(ctx, typed.SearchRequest{Index: ..., ...})` |
| `esdsl.NewMatchQuery(...)`, `some.Int(3)` | struct literals: `?T` takes a value |
| `es.Exists(...).IsSuccess(ctx)` | `es.Exists(ctx, ...)` gives `(bool, error)` |
| `.Raw(reader)` | `RawBody: json.Raw(...)` |
| `*types.ElasticsearchError` | `typed.Error`, `typed.IsNotFound`, `typed.IsConflict` |
| an id with a slash: `url.PathEscape(id)` | `id`: path values are escaped here. Do not escape them twice |
| `elasticsearch.New(WithX(...))` | `elasticsearch.NewClient(Config{X: ...})` |

Not here: OpenTelemetry (std has none; `transport.Instrumentation` is the
interface to write it against), and what go-elasticsearch has deprecated.

`typed` is large. Only what is called gets into the program, but importing it
takes the compiler some seconds and over 1 GB of memory more.

## Working on it

`esapi/*.goc` except `esapi.goc`, and `typed/**` except `typed.goc`, `call.goc`
and `types/types.goc`, are generated: see `tools/README.md`. `scripts/es_live.sh`
runs the live tests against a server in a container.
