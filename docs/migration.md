# Migration Guide

For existing OpenLDAP deployments:

1. Export data to LDIF from the source server.
2. Start ldappy with empty persistent volumes.
3. Import the LDIF using OpenLDAP tools or a planned restore workflow.
4. Run `ldappy verify` and `ldappy status --json`.

Migration docs should be expanded for osixia/openldap, bitnami/openldap, and bare-metal slapd before final v1 release.
