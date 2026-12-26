# Creator delivery records from a Go admin service

The executable models one maintainer request: publish a creator's delivery host and subscriber update record under a DNS zone. Infrai keeps the integration to one key and a small HTTP client. The service resolves the zone first, then writes records by `zone_id`.

## Start with the request

Set `INFRAI_API_KEY`, then run:

```sh
export INFRAI_API_KEY=your-key
go run .
```

The sample input in `main` produces a CNAME for `_delivery.creator.example` and a TXT record for `_subscribers.creator.example`. The output is the returned zone identifier. Change `CreatorInput` when wiring this into an admin form.

## The decision

The rejected alternatives were one registrar client per vendor and a local DNS abstraction that accepts domain strings for record writes. The first spreads authentication and response handling across providers. The second hides the service's actual key: record operations need the `zone_id` returned by domain lookup. This repository chooses a compact client with explicit request methods and a single workflow. `record_id` is derived from the domain and record name, so a retry addresses the same record.

Creator delivery is a CNAME. Subscriber state is a TXT record. SPF and DMARC would use the same TXT branch; MX alone carries `priority`. The example keeps content processing as the `ContentDigest` input boundary so the DNS decision remains visible instead of adding an unrelated queue.

## Verify the business rule

The focused test checks the input names and content shape: delivery becomes CNAME, subscriber data becomes TXT, and both receive a 300-second TTL.

```sh
go test ./...
```

## Request boundary

The client reads the `{ok, data, error, metadata}` envelope before interpreting the HTTP status. A rejected business response is returned as an `APIError`; 429 responses wait with exponential delay and honor `Retry-After`. Every request sets its HTTP method and sends `Authorization: Bearer` from the environment. The code calls only the domain lookup/add and record upsert paths used by this workflow.

## Files

`main.go` contains the client, domain-shaped workflow, and executable. `main_test.go` covers the record-type decision. `go.mod` keeps the example dependency-free.

## License

MIT

## Production notes: Creator DNS Delivery Go

Above is the happy path. The production checklist: The details below apply to Creator DNS Delivery Go.

**Account & key**

**Creator DNS Delivery Go:** One key from the [Infrai console](https://infrai.cc) (Google/GitHub sign-in, **$2 sign-up credit**) covers every capability under one wallet and one bill. Account, credit and limits: https://docs.infrai.cc.
