package mongostore

import (
	"context"
	"errors"
	"fmt"
	"reflect"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"agenthub/internal/shared/fault"
)

// newRegistry 让没有固定结构的内容读出来是普通的 map 和切片，可以直接编码成 JSON。
func newRegistry() *bson.Registry {
	registry := bson.NewRegistry()
	registry.RegisterTypeMapEntry(bson.TypeEmbeddedDocument, reflect.TypeFor[map[string]any]())
	registry.RegisterTypeMapEntry(bson.TypeArray, reflect.TypeFor[[]any]())
	return registry
}

// collection 封装各个仓储共用的读写。Doc 是保存的格式，Item 是领域类型。
type collection[Doc, Item any] struct {
	col     *mongo.Collection
	toItem  func(Doc) Item
	missing string
}

func (c collection[Doc, Item]) insert(ctx context.Context, doc Doc) error {
	_, err := c.col.InsertOne(ctx, doc)
	if mongo.IsDuplicateKeyError(err) {
		return fault.Wrap(fault.KindConflict, "数据已经存在", err)
	}
	if err != nil {
		return fmt.Errorf("insert into %s: %w", c.col.Name(), err)
	}
	return nil
}

func (c collection[Doc, Item]) findOne(ctx context.Context, filter bson.M) (Item, error) {
	var doc Doc
	var empty Item
	err := c.col.FindOne(ctx, filter).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return empty, fault.NotFound(c.missing)
	}
	if err != nil {
		return empty, fmt.Errorf("find in %s: %w", c.col.Name(), err)
	}
	return c.toItem(doc), nil
}

func (c collection[Doc, Item]) find(ctx context.Context, filter bson.M, sort bson.D, limit int) ([]Item, error) {
	query := options.Find().SetSort(sort)
	if limit > 0 {
		query.SetLimit(int64(limit))
	}
	cursor, err := c.col.Find(ctx, filter, query)
	if err != nil {
		return nil, fmt.Errorf("query %s: %w", c.col.Name(), err)
	}
	var docs []Doc
	if err := cursor.All(ctx, &docs); err != nil {
		return nil, fmt.Errorf("read %s: %w", c.col.Name(), err)
	}
	items := make([]Item, 0, len(docs))
	for _, doc := range docs {
		items = append(items, c.toItem(doc))
	}
	return items, nil
}

// updateOne 返回是否有符合条件的数据。
func (c collection[Doc, Item]) updateOne(ctx context.Context, filter, set bson.M) (bool, error) {
	result, err := c.col.UpdateOne(ctx, filter, bson.M{"$set": set})
	if err != nil {
		return false, fmt.Errorf("update %s: %w", c.col.Name(), err)
	}
	return result.MatchedCount > 0, nil
}

func (c collection[Doc, Item]) deleteMany(ctx context.Context, filter bson.M) error {
	if _, err := c.col.DeleteMany(ctx, filter); err != nil {
		return fmt.Errorf("delete from %s: %w", c.col.Name(), err)
	}
	return nil
}

var (
	oldestFirst = bson.D{{Key: "created_at", Value: 1}, {Key: "_id", Value: 1}}
	newestFirst = bson.D{{Key: "created_at", Value: -1}, {Key: "_id", Value: -1}}
)
