package dbclient

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"sort"
	"strconv"
	"sync"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

func init() {
	registerDriver(KindMongo, func(c Connection) (Driver, error) {
		o := options.Client()
		if c.URI != "" {
			o.ApplyURI(c.URI)
		} else {
			o.SetHosts([]string{net.JoinHostPort(c.Host, strconv.Itoa(c.Port))})
			o.SetDirect(true)
			if c.User != "" {
				o.SetAuth(options.Credential{Username: c.User, Password: c.Password, PasswordSet: c.Password != "", AuthSource: "admin"})
			}
		}
		if c.TLS || c.TLSSkipVer {
			o.SetTLSConfig(&tls.Config{ServerName: c.Host, InsecureSkipVerify: c.TLSSkipVer, MinVersion: tls.VersionTLS12})
		}
		o.SetAppName("shikigami")
		o.SetMaxPoolSize(4)
		o.SetConnectTimeout(10 * time.Second)
		o.SetServerSelectionTimeout(10 * time.Second)
		cl, err := mongo.Connect(o)
		if err != nil {
			return nil, err
		}
		return &mongoDriver{c: c, cl: cl}, nil
	})
}

type mongoDriver struct {
	c  Connection
	cl *mongo.Client

	mu sync.Mutex
	ok bool // server sudah terpilih (ping sukses)
}

// ready memastikan server terjangkau dengan batas 10 dtk supaya galat koneksi
// muncul cepat dan jelas, bukan menunggu seluruh timeout query.
func (d *mongoDriver) ready(ctx context.Context) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.ok {
		return nil
	}
	pctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := d.cl.Ping(pctx, readpref.PrimaryPreferred()); err != nil {
		return err
	}
	d.ok = true
	return nil
}

func (d *mongoDriver) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return d.cl.Disconnect(ctx)
}

func (d *mongoDriver) Ping(ctx context.Context) (string, error) {
	if err := d.ready(ctx); err != nil {
		return "", err
	}
	var out struct {
		Version string `bson:"version"`
	}
	if err := d.cl.Database("admin").RunCommand(ctx, bson.D{{Key: "buildInfo", Value: 1}}).Decode(&out); err == nil && out.Version != "" {
		return "MongoDB " + out.Version, nil
	}
	return "MongoDB (ping ok)", nil
}

func (d *mongoDriver) Browse(ctx context.Context, req BrowseReq) (*BrowseResult, error) {
	if err := d.ready(ctx); err != nil {
		return nil, err
	}
	res := &BrowseResult{}
	switch req.Op {
	case "databases":
		r, err := d.cl.ListDatabases(ctx, bson.D{})
		if err != nil {
			return nil, err
		}
		for _, db := range r.Databases {
			res.Items = append(res.Items, Item{Name: db.Name, Kind: "database", Meta: map[string]any{"sizeOnDisk": db.SizeOnDisk, "system": db.Name == "admin" || db.Name == "local" || db.Name == "config"}})
		}
		return res, nil
	case "collections":
		if req.Database == "" {
			return nil, errors.New("database wajib diisi")
		}
		db := d.cl.Database(req.Database)
		specs, err := db.ListCollectionSpecifications(ctx, bson.D{})
		if err != nil {
			return nil, err
		}
		sort.Slice(specs, func(i, j int) bool { return specs[i].Name < specs[j].Name })
		const maxItems, maxCounts = 1000, 200
		if len(specs) > maxItems {
			specs = specs[:maxItems]
			res.Truncated = true
		}
		res.Items = make([]Item, len(specs))
		var wg sync.WaitGroup
		sem := make(chan struct{}, 8)
		for i, sp := range specs {
			kind := "collection"
			if sp.Type == "view" {
				kind = "view"
			}
			res.Items[i] = Item{Name: sp.Name, Kind: kind, Meta: map[string]any{}}
			if kind != "collection" || i >= maxCounts {
				continue
			}
			wg.Add(1)
			sem <- struct{}{}
			go func(i int, name string) {
				defer wg.Done()
				defer func() { <-sem }()
				if n, err := db.Collection(name).EstimatedDocumentCount(ctx); err == nil {
					res.Items[i].Meta["estCount"] = n
				}
			}(i, sp.Name)
		}
		wg.Wait()
		return res, nil
	}
	return nil, fmt.Errorf("operasi browse %q tidak didukung untuk MongoDB", req.Op)
}

// killByComment membatalkan operasi server yang diberi komentar tertentu (best-effort;
// butuh hak inprog/killop). Dipanggil saat query dibatalkan pengguna.
func (d *mongoDriver) killByComment(comment string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	admin := d.cl.Database("admin")
	cur, err := admin.Aggregate(ctx, mongo.Pipeline{
		{{Key: "$currentOp", Value: bson.D{{Key: "allUsers", Value: true}}}},
		{{Key: "$match", Value: bson.D{{Key: "command.comment", Value: comment}}}},
	})
	if err != nil {
		return
	}
	var ops []struct {
		OpID any `bson:"opid"`
	}
	if err := cur.All(ctx, &ops); err != nil {
		return
	}
	for _, op := range ops {
		_ = admin.RunCommand(ctx, bson.D{{Key: "killOp", Value: 1}, {Key: "op", Value: op.OpID}}).Err()
	}
}

func docToJSON(raw bson.Raw) json.RawMessage {
	b, err := bson.MarshalExtJSON(raw, false, false)
	if err != nil {
		b, _ = json.Marshal(map[string]string{"_galat": "dokumen tidak bisa diubah ke JSON"})
		return b
	}
	if len(b) > MaxCellBytes {
		clipped, _ := clipString(string(b), MaxCellBytes/2)
		b, _ = json.Marshal(map[string]any{"_terpotong": true, "_awal": clipped})
	}
	return b
}

func (d *mongoDriver) Query(ctx context.Context, req QueryReq, limit int) (*Result, error) {
	mq := req.Mongo
	if mq == nil || mq.Collection == "" {
		return nil, errors.New("koleksi wajib diisi")
	}
	if req.Database == "" {
		return nil, errors.New("database wajib diisi")
	}
	if err := d.ready(ctx); err != nil {
		return nil, err
	}
	ro := req.ReadOnly()
	coll := d.cl.Database(req.Database).Collection(mq.Collection)
	comment := ""
	if req.QueryID != "" {
		comment = "shikigami:" + req.QueryID
	}

	var cur *mongo.Cursor
	switch mq.Mode {
	case "", "find":
		filter, err := parseExtJSONDoc(mq.Filter, "filter")
		if err != nil {
			return nil, err
		}
		proj, err := parseExtJSONDoc(mq.Projection, "projection")
		if err != nil {
			return nil, err
		}
		sort, err := parseExtJSONDoc(mq.Sort, "sort")
		if err != nil {
			return nil, err
		}
		if ro {
			if err := checkMongoJS(filter); err != nil {
				return nil, err
			}
		}
		fo := options.Find().SetLimit(int64(limit) + 1)
		if len(proj) > 0 {
			fo.SetProjection(proj)
		}
		if len(sort) > 0 {
			fo.SetSort(sort)
		}
		if mq.Skip > 0 {
			fo.SetSkip(mq.Skip)
		}
		if comment != "" {
			fo.SetComment(comment)
		}
		cur, err = coll.Find(ctx, filter, fo)
		if err != nil {
			return nil, err
		}
	case "aggregate":
		p, err := parseExtJSONPipeline(mq.Pipeline)
		if err != nil {
			return nil, err
		}
		if err := CheckMongoPipeline(p, ro); err != nil {
			return nil, err
		}
		last := p[len(p)-1][0].Key
		if !mongoWriteStages[last] {
			p = append(p, bson.D{{Key: "$limit", Value: int64(limit) + 1}})
		}
		ao := options.Aggregate()
		if comment != "" {
			ao.SetComment(comment)
		}
		cur, err = coll.Aggregate(ctx, p, ao)
		if err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("mode %q tidak dikenal; pilih find atau aggregate", mq.Mode)
	}
	defer func() {
		cctx, c := context.WithTimeout(context.Background(), 3*time.Second)
		defer c()
		_ = cur.Close(cctx)
	}()

	// Pembatalan pengguna: hentikan operasi di server, bukan hanya memutus klien.
	done := make(chan struct{})
	defer close(done)
	if comment != "" {
		go func() {
			select {
			case <-ctx.Done():
				if errors.Is(ctx.Err(), context.Canceled) {
					d.killByComment(comment)
				}
			case <-done:
			}
		}()
	}

	res := &Result{Kind: "docs", Docs: []json.RawMessage{}}
	bud := newBudget()
	for cur.Next(ctx) {
		if len(res.Docs) >= limit || bud.exhausted() {
			res.Truncated = true
			res.TruncReason = fmt.Sprintf("hasil dipotong pada %d dokumen", len(res.Docs))
			if bud.exhausted() {
				res.TruncReason = "hasil dipotong: melewati batas ukuran respons"
			}
			break
		}
		doc := docToJSON(cur.Current)
		bud.take(len(doc))
		res.Docs = append(res.Docs, doc)
	}
	if err := cur.Err(); err != nil {
		return nil, err
	}
	res.RowCount = len(res.Docs)
	return res, nil
}
