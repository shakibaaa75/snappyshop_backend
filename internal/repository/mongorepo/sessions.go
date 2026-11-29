package mongorepo

import (
	"context"
	"errors"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"shopbd/backend/internal/database"
	"shopbd/backend/internal/models"
	"shopbd/backend/internal/repository"
)

// Sessions implements repository.SessionRepository.
type Sessions struct{ col *mongo.Collection }

func NewSessions(db *mongo.Database) *Sessions {
	return &Sessions{col: db.Collection(database.SessionsCollection)}
}

func (r *Sessions) Create(ctx context.Context, s *models.Session) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()
	_, err := r.col.InsertOne(ctx, s)
	return err
}

func (r *Sessions) FindByID(ctx context.Context, id string) (*models.Session, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()
	var s models.Session
	err := r.col.FindOne(ctx, bson.D{{Key: "_id", Value: id}}).Decode(&s)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, repository.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *Sessions) ListByUser(ctx context.Context, userID string, limit int) ([]models.Session, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()
	if limit <= 0 || limit > 500 {
		limit = 500
	}
	opts := options.Find().
		SetSort(bson.D{{Key: "lastActiveAt", Value: -1}}).
		SetLimit(int64(limit)).
		// The raw User-Agent is kept for support but never needed here.
		SetProjection(bson.D{{Key: "userAgent", Value: 0}})
	cur, err := r.col.Find(ctx, bson.D{{Key: "userId", Value: userID}}, opts)
	if err != nil {
		return nil, err
	}
	out := []models.Session{}
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// Touch only ever moves lastActiveAt forward, so a slow background write
// cannot overwrite a newer one.
func (r *Sessions) Touch(ctx context.Context, id string, at time.Time) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()
	_, err := r.col.UpdateOne(ctx,
		bson.D{{Key: "_id", Value: id}},
		bson.D{{Key: "$max", Value: bson.D{{Key: "lastActiveAt", Value: at}}}},
	)
	return err
}

func (r *Sessions) Extend(ctx context.Context, id string, expiresAt, activeAt time.Time) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()
	_, err := r.col.UpdateOne(ctx,
		bson.D{{Key: "_id", Value: id}, {Key: "revokedAt", Value: nil}},
		bson.D{
			{Key: "$set", Value: bson.D{{Key: "expiresAt", Value: expiresAt}}},
			{Key: "$max", Value: bson.D{{Key: "lastActiveAt", Value: activeAt}}},
		},
	)
	return err
}

func (r *Sessions) SetDevice(ctx context.Context, id, deviceIDHash string) error {
	ctx, cancel := withTimeout(ctx)
	defer cancel()
	_, err := r.col.UpdateOne(ctx,
		bson.D{{Key: "_id", Value: id}, {Key: "deviceIdHash", Value: bson.D{{Key: "$in", Value: bson.A{nil, ""}}}}},
		bson.D{{Key: "$set", Value: bson.D{{Key: "deviceIdHash", Value: deviceIDHash}}}},
	)
	return err
}

// Revoke matches only an active session (and, with userID, only the owner's),
// so concurrent sign-outs and foreign IDs both report false.
func (r *Sessions) Revoke(ctx context.Context, id, userID string, at time.Time, reason string) (bool, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()
	filter := bson.D{{Key: "_id", Value: id}, {Key: "revokedAt", Value: nil}}
	if userID != "" {
		filter = append(filter, bson.E{Key: "userId", Value: userID})
	}
	res, err := r.col.UpdateOne(ctx, filter, bson.D{{Key: "$set", Value: bson.D{
		{Key: "revokedAt", Value: at},
		{Key: "revokeReason", Value: reason},
	}}})
	if err != nil {
		return false, err
	}
	return res.ModifiedCount == 1, nil
}

// RevokeAllForUser reads the IDs first so the caller can mark exactly those
// sessions revoked in the shared cache; the update then only touches rows
// that are still active, so a session that ended in between is not counted.
func (r *Sessions) RevokeAllForUser(ctx context.Context, userID, exceptID string, at time.Time, reason string) ([]string, error) {
	ctx, cancel := withTimeout(ctx)
	defer cancel()
	filter := bson.D{{Key: "userId", Value: userID}, {Key: "revokedAt", Value: nil}}
	if exceptID != "" {
		filter = append(filter, bson.E{Key: "_id", Value: bson.D{{Key: "$ne", Value: exceptID}}})
	}
	cur, err := r.col.Find(ctx, filter, options.Find().SetProjection(bson.D{{Key: "_id", Value: 1}}))
	if err != nil {
		return nil, err
	}
	var rows []struct {
		ID string `bson:"_id"`
	}
	if err := cur.All(ctx, &rows); err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	if len(ids) == 0 {
		return ids, nil
	}
	_, err = r.col.UpdateMany(ctx,
		bson.D{{Key: "_id", Value: bson.D{{Key: "$in", Value: ids}}}, {Key: "revokedAt", Value: nil}},
		bson.D{{Key: "$set", Value: bson.D{
			{Key: "revokedAt", Value: at},
			{Key: "revokeReason", Value: reason},
		}}},
	)
	if err != nil {
		return nil, err
	}
	return ids, nil
}
