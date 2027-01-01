# Mongo Portal and SchemaAtlas coexistence

SchemaAtlas is a separate application. It neither replaces Mongo Portal nor changes its package name. Existing charts, images, endpoints, releases and data remain in place. There is no automatic migration or deprecation.

1. Inventory your existing Mongo Portal namespace, release, database addresses, authentication database, TLS chain and access model without copying credential values.
2. Create a separate SchemaAtlas namespace, hostname, user Secret, TLS Secret and metadata store. Do not mount a Mongo Portal claim, reuse its session key or import its users.
3. Create a new dedicated reader on a synthetic or approved database. Set one target per database. Use TLS and grant only the required collection reads, index listing and metadata privileges. Replica lag needs the separately reviewed replSetGetStatus privilege. Omit it if inappropriate.
4. Compare discovery, redaction and bounded queries. SchemaAtlas uses its own accounts and a service identity per source. Mongo Portal's per-user MongoDB privileges and administrative operations do not automatically translate.
5. Retain Mongo Portal for unsupported operations. Keep both URLs available throughout acceptance. For rollback, stop directing users to the new hostname and revoke only the separate reader after preserving its audit evidence.

There is no change to Mongo Portal’s vendor relationships or ownership. SchemaAtlas is independent of MongoDB, Inc. and other database vendors.
