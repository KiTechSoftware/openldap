# API Security

The API is opt-in and requires bearer token authentication when enabled.

Required settings:

```bash
LDAPPY_API_ENABLED=true
LDAPPY_API_TOKEN_FILE=/run/secrets/ldappy_api_token
```

Security controls in v1:

- `/v1` route namespace
- bearer token auth with constant-time comparison
- method enforcement
- JSON content-type enforcement on mutating requests
- request body size limit
- LDAP DN parsing and base DN containment checks
- LDAP filter parsing and length limits
- mutation audit logs with request ID, actor, operation, target DN, and result
