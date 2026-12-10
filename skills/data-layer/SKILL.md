---
description: Use for Amazon advertising, sales, inventory, or listing data from Commerce Spine, including PPC reviews, rankings, trends, ASINs, campaigns, keywords, and search terms. Query the read-only Data Layer with explicit account scope. Start with aggregated metrics and a single bounded page, then drill into specific items as needed.
---

# Commerce Spine Data Layer

Answer the user's Amazon performance questions by running **read-only** GraphQL
queries against the Commerce Spine Data Layer with the `commercespine-gql` command. Only
queries are allowed — never mutations or subscriptions.

## Start with a summary

- Choose the account, date range, and level of detail the question needs. For a
  PPC review, start with account performance, then rank campaigns or advertised
  products over the period. For an ASIN question, filter `advertisedProductPerformance`
  by `product` first and use the relevant campaign IDs for the keyword or
  search-term drill-down.
- Aggregate in the API with `groupBy` and select only the metrics needed. For
  rankings, group at the requested level and order by the relevant aggregate
  before limiting the first page. Break out dates only for a time trend. For a
  named keyword list, filter with `where.keywordText.in` and group by `keywordText`
  to get one subtotal per keyword.
- Read the first page by default and reuse results already fetched for the
  question. A cursor is an option for retrieving more rows. Each page creates
  another warehouse query and can rescan the same data.

## The schema is discovered, not memorized

This skill does **not** ship an entity/field list. The API publishes its own
catalog, and that catalog is the source of truth — it is updated server-side, so
it is always current while any list written here would go stale.

- **Entities and fields** → ask the API: `dataCatalog`, then `dataAsset`.
- **How to build the query around them** → [`reference.md`](reference.md): the
  query envelope, filter operators, scalars, and the things the catalog does not
  report (`derived` KPIs, inventory/listing nested groups, which entities reject
  `dateRange`).

Do not guess field names, do not rely on GraphQL introspection (it is disabled
server-side), and do not assume the entity list from a previous session.

## Workflow

1. **Ensure a token exists.** If unsure, run `commercespine-config`. If no token,
   tell the user to run `/commercespine:login` and stop until connected.

2. **List the entities — always, before anything else.** This is cheap (~2 KB)
   and tells you what exists right now:

   ```bash
   commercespine-gql --query '{ dataCatalog { entity description layer queryable dateField } }'
   ```

   Read the descriptions and pick the entity whose grain matches the question.
   Ads questions are usually `L2` `*Performance` entities; stock and listing
   questions are usually `L1` snapshots.

3. **Fetch that entity's fields** (~4 KB each — only the ones you need):

   ```bash
   commercespine-gql --query '{ dataAsset(asset: "campaignPerformance") {
     entity description layer dataset table accountField dateField queryable
     fields { name type filterable groupable sortable aggregatable } } }'
   ```

   `asset` is the **entity name**, not the catalog `id`. `groupable`, `sortable`
   and `aggregatable` map straight onto `groupBy`, `orderBy` and `totals`.
   **`filterable` is not reliable** — the catalog flags almost everything
   filterable while the real `<Entity>Where` is much narrower, so take `where`
   keys from §6d of [`reference.md`](reference.md), not from the flag. See §2
   there for the full mapping, including the trap where `groupBy` silently
   returns `null` for name/label fields.

4. **Resolve accounts.** Run `amazonAccounts` to get account `id`s and
   marketplaces when they are not already known. Pass the relevant `id`s as
   explicit `accountIds`, including the intended set for multi-account reviews.
   Use the full token scope only when the task explicitly covers every authorized
   account. Omitted or empty `accountIds` can expand the query to that full scope.

   **`inventory` and `listing` require a specific `accountIds`.** They are wide
   L1 snapshots with no date range to bound them, so an unscoped query scans
   every account in the token's scope and can blow the bytes-billed cap outright.
   Ask the user which account they mean — do not fall back to the full scope for
   these two.

5. **Pick the date range.** Time-series entities **require**
   `dateRange { from, to }` (`YYYY-MM-DD`); snapshot entities (`inventory`,
   `listing`) **reject** it. §6a of [`reference.md`](reference.md) says which is
   which — note the catalog reports a `dateField` even for snapshots, so it
   cannot answer this for you. Use the range requested. For a routine PPC review
   without a date range, use a 14-day window ending on the latest available
   report date. Add the preceding 14 days when comparing periods. State the dates.
   Check `dataFreshness` when you need the latest available date or are using an
   entity for the first time. `latestReportDate: null` means no data in scope.

6. **Build the query** from the catalog output plus
   [`reference.md`](reference.md): select only the fields you need, add `where`
   filters supported by the entity, then `groupBy` / `orderBy`. Start with
   `pagination.first` of 50 or fewer for rankings or detail lists, and size a
   bounded aggregate series to the rows needed. Select only the derived KPIs the
   question uses, such as `derived { acos roas }`. Prefer GraphQL variables over
   string interpolation and pass them with `--variables`.

7. **Run it:**

   ```bash
   commercespine-gql --query '<gql>' --variables '<json>'
   ```

   or pipe the query on stdin: `echo '<gql>' | commercespine-gql`.

8. **Review coverage before requesting more.** Use `queryInfo.bytesProcessed`
   as a signal for the L2 rows query. If the first page answers the question,
   stop. If more detail is needed, narrow the filters or regroup first. When the
   task specifically needs more raw rows, set a page or row limit before using
   `pagination.after`. For a complete, large dataset, use an export if available
   or agree on a bounded retrieval with the user. See §3 of
   [`reference.md`](reference.md).

9. **Present** results as concise tables/summaries. `Decimal` values come back as
   strings. State the account, dates, and any top-N or partial coverage. Use
   grouped rows for subtotals. Request `totals` once for the filtered scope only
   when the user needs a grand total beyond the returned groups. In L2 it can run
   a separate warehouse query.

   **A missing row is not proof the thing does not exist.** Rows exist only for
   entities that were active or emitted metrics in the window you asked for, so
   an archived or paused campaign, keyword or product with no activity simply
   will not appear. Say "no data for that range" and offer a wider window —
   never "that campaign doesn't exist" or "you have no such keyword." See §6f of
   [`reference.md`](reference.md).

## Example — list what's available, then drill in

```bash
commercespine-gql --query '{ dataCatalog { entity description layer queryable } }'
```

```bash
commercespine-gql --query '{ amazonAccounts { id storeName marketplaceName countryCode currencyCode isActive } }'
```

Full worked example (catalog → fields → query) is §7 of
[`reference.md`](reference.md).

## Handling errors

- **Exit code 2 (authentication):** token missing or rejected → tell the user to
  run `/commercespine:login`, then retry. (See the `commercespine:authentication` skill.)
- **GraphQL errors (exit 1):** read stderr and match it against the error table
  in §8 of [`reference.md`](reference.md). Most are a non-filterable field in
  `where`, a `Decimal` filter passed as a number, or `dateRange` on a snapshot
  entity. Re-run `dataAsset` for the entity rather than guessing a correction.
- **Unreachable API:** for local dev, confirm the GraphQL server (see
  `commercespine-config` for the URL) is running.

## Guardrails

- Read-only only: never write `mutation`/`subscription` — `commercespine-gql` refuses
  them anyway.
- Never print or ask the user for the raw token.
- Keep `pagination.first` ≤ 500. Page size controls the number of returned rows.
  Account scope, date range, filters, and selected columns affect what the
  warehouse may need to read.
- Don't pull the full catalog with `fields` for every entity (~50 KB) when one
  `dataAsset` call will do.
