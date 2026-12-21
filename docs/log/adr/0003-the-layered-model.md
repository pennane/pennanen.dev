# 3. The layered model

**Status:** accepted · 2026-11-15

## Context

Data flows in from many sources and ap adds some by hand. Syncs used to
write straight into everything: `letterboxd/record.go` created items, set
statuses, added and removed tags and decided a film's kind; Spotify did the
same across `statuses.go`, `tracklists.go` and `listening.go`. Each source
carried its own copy of the rules for who may change what, so each new
source needed its own decision, and nobody could hold the whole in mind.

## Decision

The log is five layers:

```
5. Presentation   what shows and how           settings, field types, visibility
4. Rules          records + world → proposals   status/tag/match/entry proposals
3. Takes          ap's, irreplaceable           entry, status choice, scores, rank,
                                                tags, prose, link edits, dismissal
2. World          derived from records          items, identity, kind, fields
                                                (verdicts), links, inheritance
1. Records        lossless                      claims, observations, readings
```

- Each layer reads only the layers below it. When ap corrects the world (a
  field, a match, a link), that correction is a record from the source
  `ap`, so the world does not read takes. One exception: a fold asks whether
  ap wrote on an item, in one function
  ([ADR 14](./0014-played-albums-are-logged.md)).
- Sources write only **records** ([ADR 4](./0004-records-are-lossless.md)).
- **Takes** are ap's opinions of things: entries, status and tag choices,
  dismissal ([ADR 6](./0006-takes-are-irreplaceable.md)). ap writes takes
  and `ap` records, nothing else.
- The **world**, **rules** and **presentation** are derived. They are
  stored, not computed when read. Writing a record or a take marks what it
  touches **dirty**; one derivation pass rederives each dirty item and its
  one-step neighbours through links, then reruns rules and the projection
  for them. `target`: no projection is stored yet, and rules rerun for a
  whole source, not for dirty items. Each caller starts them itself.
- Items are part of the world, derived like everything else in it. An
  **item** is the records that share an **identity**. It has a stable id
  and slug and a set of identities; identities that arrive later, like an
  IGDB match on a Steam game, join the set without changing either.
  **Matching** links records across sources: a sure match is derived, and
  one the rules miss is made by hand, as an `ap` record. An item's **kind**
  is derived too, so a film found to be a series **moves**, keeping its id
  and entry.
- Two items found to share an identity **fold** into one
  ([ADR 14](./0014-played-albums-are-logged.md)). The one ap wrote on keeps
  its id, under the shorter slug. When ap wrote on both, they stay apart.
  `target`: a fold moves the folded item's takes to the item that stays,
  and no fold deletes a take.
- A full **rebuild** runs at start, before serving, in batches with one
  transaction each. Today the readers and derive versions trigger it, and
  rules rerun at every start.

## Consequences

- A new source is a fetch that writes records, a derive, and maybe rules. It
  can't touch takes, links or entries.
- A rebuild resettles the world from records and gives the same log. It
  does not wipe items, because takes hang on them.
- Requests stay cheap on the VPS ([ADR 1](./0001-one-binary-on-the-vps.md)):
  they only read stored rows. `target`: until the projection is stored,
  requests resolve presentation from stored rows, cached until the next
  write.
- A change to a derive, reader, rule or projection needs its version bumped,
  or stored results stay as they were.
