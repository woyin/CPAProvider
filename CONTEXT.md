# CPA Provider Extensions

This context defines provider integration and deterministic model routing extensions for CLIProxyAPI (CPA).

## Language

**Provider Adapter**:
An integration that authenticates with one upstream provider and translates its protocol to and from CPA's normalized request path.
_Avoid_: Provider, API compatibility layer

**Combo**:
A named, client-addressable virtual model whose routing policy selects one member model for a request.
_Avoid_: Model group, alias

**Member Model**:
A concrete model exposed by a Provider Adapter and eligible for selection by a Combo.
_Avoid_: Combo model, backend

**Routing Policy**:
An ordered set of explicit match rules and a fallback that selects candidate Member Models deterministically.
_Avoid_: Auto routing, intelligent selection

**Pre-output Failover**:
Trying the next candidate only before any generated token or side effect has been exposed to the client.
_Avoid_: Retry, replay

**Credential Pool**:
The configured collection of API keys for one Provider Adapter, from which it selects a usable key for an upstream request.
_Avoid_: API key, account

**Command Code Adapter**:
The API-key-authenticated Provider Adapter for Command Code's generation API and its non-SSE streaming response protocol. It accepts multiple configured keys through a Credential Pool.
_Avoid_: CommanderCoder, CMC provider

**Capability Predicate**:
A Routing Policy condition based only on a request's required tools, visual/file input, or estimated context length.
_Avoid_: Client rule, header rule

**Static Combo Configuration**:
The declarative plugin configuration that defines Combos and takes effect on plugin start or configuration reload.
_Avoid_: Combo database, runtime combo management

**Key Quarantine**:
The temporary exclusion of one Credential Pool key after an upstream authentication or availability failure.
_Avoid_: Provider outage, global key disablement

**Capability Catalog**:
The versioned, tested declaration of Member Models and the request capabilities each supports.
_Avoid_: Live model discovery, assumed capability

**Capability Mismatch**:
A request that requires a capability absent from the selected Member Model.
_Avoid_: Graceful degradation, best effort

**Key-first Failover**:
Trying eligible keys for the selected Member Model before advancing the Combo to its next Member Model.
_Avoid_: Immediate model fallback

**Activation Validation**:
The all-or-nothing validation of Static Combo Configuration before the plugin accepts traffic.
_Avoid_: Best-effort configuration, partial startup

**Request Deadline**:
The single client-supplied time budget shared by all Key-first and Member Model fallback attempts.
_Avoid_: Per-attempt timeout

**Combo Namespace**:
The `combo/<name>` model-name prefix reserved for client-addressable Combos.
_Avoid_: Unqualified Combo name

**Stateless Provider Session**:
An upstream conversation or session identifier created for one CPA request and not retained by the plugin.
_Avoid_: Persistent thread, cross-request session

**Official Endpoint**:
The fixed, Provider-owned upstream API address used by an Adapter and reached through CPA's global network configuration.
_Avoid_: Custom base URL, per-provider gateway
