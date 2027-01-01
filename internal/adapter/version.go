package adapter

import (
	"context"
	"go.mongodb.org/mongo-driver/v2/bson"
	"regexp"
	"strings"
)

var numericVersion = regexp.MustCompile("^[0-9]+([.][0-9]+){0,3}")

// Read-only roles may lack metadata access. Strip server-supplied build text.
func ServerVersion(ctx context.Context, conn Adapter) string {
	var value string
	switch a := conn.(type) {
	case *pg:
		_ = a.p.QueryRow(ctx, "SHOW server_version").Scan(&value)
	case *myDB:
		_ = a.pool.QueryRowContext(ctx, "SELECT VERSION()").Scan(&value)
	case *document:
		var build struct{ Version string }
		if a.client.Database(a.Database).RunCommand(ctx, bson.D{{Key: "buildInfo", Value: 1}}).Decode(&build) == nil {
			value = build.Version
		}
	case *cache:
		info, err := a.r.Info(ctx, "server").Result()
		if err == nil {
			for _, line := range strings.Split(info, "\n") {
				if strings.HasPrefix(line, "redis_version:") || strings.HasPrefix(line, "valkey_version:") {
					value = strings.SplitN(line, ":", 2)[1]
				}
			}
		}
	}
	if v := numericVersion.FindString(value); v != "" {
		return v
	}
	return "unavailable"
}
