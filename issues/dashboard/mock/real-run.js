// Made by build-real.py from Conflux's event logs. Don't edit by hand.
const REAL={
 "id": "manifest",
 "work": "manifest",
 "runid": "manifest-20270101-6e48",
 "real": true,
 "state": "done",
 "elapsed": 94.45,
 "limit": 25,
 "extra": 0.17722710000000003,
 "asks": [
  {
   "id": "Q-1",
   "at": 69.63,
   "item": "added-1",
   "raw": "Item pr10 proposes a new item \"Point code comments at the docs that replaced the manifest proposal\" (ID point-code-comments-at-the-docs-that-replaced-th, repo pantry, depends on pr10); its spec is in ~/.local/state/conflux/runs/manifest-20270101-6e48/proposals/point-code-comments-at-the-docs-that-replaced-th.md. Answer accept to add it to this run, or reject to leave it out.",
   "options": [
    "accept",
    "reject"
   ],
   "answered": 75.55,
   "answer": "accept"
  }
 ],
 "final": [
  89.75,
  94.45,
  "passed"
 ],
 "branch": "conflux/manifest",
 "items": [
  {
   "id": "pr02",
   "title": "Manifest line edits",
   "after": [],
   "state": "done",
   "attempt": 1,
   "cost": 1.2360408999999999,
   "segs": [
    [
     "write",
     0.0,
     6.2
    ],
    [
     "check",
     6.2,
     7.73
    ],
    [
     "review",
     7.73,
     8.17
    ],
    [
     "merge",
     8.17,
     11.87
    ]
   ],
   "fail": [],
   "notes": [
    "The fallback drops every comment, and writes `~/` paths expanded to the home directory, because `LocalPath` holds the expanded path. `catalogs.yaml` has the same behavior. It applies when `catalogs` or `components` is written in flow style and holds something.",
    "The renamed file gets default permissions, not the old file's, as in Pantry's other atomic writes.",
    "`writeAtomically` in `src/Pantry/Catalogs.hs` replaces a symbolic link to `catalogs.yaml` with a plain file. That was there before, and I didn't change it."
   ]
  },
  {
   "id": "pr05",
   "title": "Plan a sync (no command yet)",
   "after": [],
   "state": "done",
   "attempt": 1,
   "cost": 2.0467532,
   "segs": [
    [
     "write",
     0.0,
     7.92
    ],
    [
     "check",
     7.92,
     9.57
    ],
    [
     "review",
     9.57,
     10.53
    ],
    [
     "queue",
     10.53,
     11.87
    ],
    [
     "merge",
     11.87,
     13.7
    ]
   ],
   "fail": [],
   "notes": [
    "For pr06: an upgraded entry can require one that the same sync installs, so the requires order has to cover `syncUpgrade` and `syncInstall` together. Running all upgrades first can leave an entry without its requirement if that install then fails.",
    "`readSubscriptions` writes the default `catalogs.yaml` when none exists, so `planSync` does too, as every other command does. This matters for \"answering no changes nothing on disk\" on a new machine."
   ]
  },
  {
   "id": "pr06",
   "title": "pantry sync: follow, install, upgrade, adopt",
   "after": [
    "pr05"
   ],
   "state": "done",
   "attempt": 3,
   "cost": 5.8690349,
   "segs": [
    [
     "write",
     13.7,
     26.58
    ],
    [
     "check",
     26.58,
     28.18
    ],
    [
     "review",
     28.18,
     31.23
    ],
    [
     "write",
     31.23,
     33.18
    ],
    [
     "check",
     33.18,
     35.03
    ],
    [
     "review",
     35.03,
     36.93
    ],
    [
     "write",
     36.93,
     39.02
    ],
    [
     "check",
     39.02,
     40.77
    ],
    [
     "review",
     40.77,
     42.4
    ],
    [
     "queue",
     42.4,
     43.75
    ],
    [
     "merge",
     43.75,
     49.33
    ]
   ],
   "fail": [
    31.23,
    36.93
   ],
   "notes": [
    "When sync has to follow a catalog, the user says yes before seeing where that catalog's entries go or any notes about them, such as \"experimental\". The first plan does name those entries. Replacing an existing folder still needs `--force`.",
    "On a new machine, the default `staples` catalog is followed but not fetched, and sync may not fetch followed catalogs without `--update`. So the first `pantry sync` skips its entries with \"staples isn't fetched yet; run pantry catalog update\". `docs/cli.md` says to use `--update` the first time. Fetching it would be friendlier, but the spec rules it out as written.",
    "For the manual 0.7.0 check: 0.7.0 can't read an `installed.yaml` holding a `version`, which Pantry 0.8.0 already writes for entries that have one. Use entries without a `version`.",
    "`runInstall` can still throw while moving folders into place. `runSync` reports that for the entry and goes on, but the entry may then be in only some of its tools. The next sync finishes it."
   ]
  },
  {
   "id": "pr07",
   "title": "pantry sync uninstalls removed entries",
   "after": [
    "pr06"
   ],
   "state": "done",
   "attempt": 1,
   "cost": 2.0654641000000002,
   "segs": [
    [
     "write",
     49.33,
     57.25
    ],
    [
     "check",
     57.25,
     59.3
    ],
    [
     "review",
     59.3,
     61.07
    ],
    [
     "merge",
     61.07,
     64.5
    ]
   ],
   "fail": [],
   "notes": [
    "There is one `manifest-installs.yaml` per machine. `pantry sync --file other.yaml` therefore uninstalls what came from the usual manifest and isn't in `other.yaml`. The plan shows it, and `docs/cli.md` says so, but `--yes` skips the question.",
    "After a catalog is renamed, its installs are reported until the user runs `sync --force`, which reinstalls them under the new name.",
    "Sync doesn't warn when it uninstalls an entry that another installed entry requires. `pantry uninstall` has no such check either."
   ]
  },
  {
   "id": "pr08",
   "title": "install and uninstall edit the manifest",
   "after": [
    "pr02",
    "pr05"
   ],
   "state": "done",
   "attempt": 2,
   "cost": 3.8709124999999998,
   "segs": [
    [
     "write",
     13.7,
     22.43
    ],
    [
     "check",
     22.43,
     24.02
    ],
    [
     "review",
     24.02,
     26.25
    ],
    [
     "queue",
     26.25,
     27.98
    ],
    [
     "merge",
     27.98,
     31.82
    ],
    [
     "write",
     31.82,
     34.48
    ],
    [
     "check",
     34.48,
     36.42
    ],
    [
     "review",
     36.42,
     41.35
    ],
    [
     "merge",
     41.35,
     43.75
    ]
   ],
   "fail": [
    31.82
   ],
   "notes": [
    "For pr07: a record can outlive its install. `--no-manifest` leaves records alone, and so does an install that is left out with a warning. With `--force`, such an install can put another catalog's entry in a recorded folder. Compare catalog and entry as well as folder before uninstalling.",
    "If the user follows one place under two names and then unfollows the one the manifest means, its lines mean the other name from then on. Uninstalling an entry that came from the unfollowed name leaves its line.",
    "When the manifest names a `ref` that differs from the one followed, `install` reuses that short name, as the spec says, and the next `sync` reports the conflict for the new entry.",
    "`uninstall` with a manifest now reads `catalogs.yaml`, which creates the default file when it's missing, as other commands do."
   ]
  },
  {
   "id": "pr09",
   "title": "pantry manifest init",
   "after": [
    "pr02",
    "pr05"
   ],
   "state": "done",
   "attempt": 1,
   "cost": 1.7035532999999996,
   "segs": [
    [
     "write",
     13.7,
     20.08
    ],
    [
     "check",
     20.08,
     21.72
    ],
    [
     "review",
     21.72,
     25.87
    ],
    [
     "merge",
     25.87,
     27.98
    ]
   ],
   "fail": [],
   "notes": [
    "`--file PATH` records the installs, as the spec says, even when the default manifest exists and doesn't list them. Once pr07 lands, a plain `pantry sync` could then uninstall them.",
    "The plan after `init` is empty only when the installs are current. An install with an update, or whose folder was deleted by hand, is still listed from the install record, and sync then upgrades or reinstalls it."
   ]
  },
  {
   "id": "pr10",
   "title": "Docs cutover, delete the proposal",
   "after": [
    "pr02",
    "pr05",
    "pr06",
    "pr07",
    "pr08",
    "pr09"
   ],
   "state": "done",
   "attempt": 1,
   "cost": 1.0401725,
   "segs": [
    [
     "write",
     64.5,
     69.63
    ],
    [
     "check",
     69.63,
     71.53
    ],
    [
     "review",
     71.53,
     77.1
    ],
    [
     "merge",
     77.1,
     79.17
    ]
   ],
   "fail": [],
   "notes": [
    "`UNIT.md` and the item specs in `backlog/manifest/` still name the deleted page. I left them because Conflux reads them and they describe the work as planned."
   ]
  },
  {
   "id": "added-1",
   "title": "Point code comments at the docs that replaced the manifest proposal",
   "after": [
    "pr10"
   ],
   "state": "done",
   "attempt": 1,
   "cost": 0.31195930000000005,
   "segs": [
    [
     "write",
     79.17,
     82.32
    ],
    [
     "check",
     82.32,
     84.43
    ],
    [
     "review",
     84.43,
     87.22
    ],
    [
     "merge",
     87.22,
     89.75
    ]
   ],
   "fail": [],
   "slug": "point-code-comments-at-the-docs-that-replaced-th",
   "by": [
    "pr10"
   ],
   "born": 69.63
  }
 ]
};
const EARLIER={
 "id": "manifest-pilot",
 "work": "manifest",
 "runid": "manifest-pilot-20270101-f781",
 "real": true,
 "state": "done",
 "elapsed": 25.55,
 "limit": 20,
 "extra": 0,
 "asks": [],
 "final": [
  23.83,
  25.55,
  "passed"
 ],
 "branch": "conflux/manifest-pilot",
 "items": [
  {
   "id": "pr01",
   "title": "Manifest file: types, parser, checks",
   "after": [],
   "state": "done",
   "attempt": 1,
   "cost": 0.9630997000000002,
   "segs": [
    [
     "write",
     0.0,
     4.6
    ],
    [
     "check",
     4.6,
     6.2
    ],
    [
     "review",
     6.2,
     6.57
    ],
    [
     "merge",
     6.57,
     10.23
    ]
   ],
   "fail": [],
   "notes": [
    "Existing bug: `withFormat` in `Pantry.Yaml` doesn't fully do what its comment and the spec say. With an unknown `format`, `withFields` around it still reports unknown top-level fields, so `catalogs.yaml` and `catalog.yaml` with `format: 2` and a new top-level field report two problems, not one. I confirmed it with `pantry validate` on such a `catalog.yaml`; `catalogs.yaml` goes through the same code. I left it alone because this item can't change existing modules. The manifest parser checks `format` first, so it isn't affected.",
    "With the first copy winning, a later duplicate's `tools` is ignored without a message."
   ]
  },
  {
   "id": "pr03",
   "title": "Manifest-installs state file",
   "after": [],
   "state": "done",
   "attempt": 1,
   "cost": 0.9787739000000001,
   "segs": [
    [
     "write",
     0.0,
     4.0
    ],
    [
     "check",
     4.0,
     5.63
    ],
    [
     "review",
     5.63,
     9.52
    ],
    [
     "queue",
     9.52,
     10.23
    ],
    [
     "merge",
     10.23,
     14.17
    ]
   ],
   "fail": [],
   "notes": [
    "The unit says only `installRecordFile` and `cliRecordFile` write into `takeDirectory (dirsState dirs)`. The state file itself, `catalogs.yaml`, is also written there (`modifyState` in `src/Pantry/Catalogs.hs`). Its name doesn't clash with `manifest-installs.yaml`.",
    "Because an unreadable file reads as empty, the next `addManaged` call that adds a record replaces it and drops the records it held. `installed.yaml` behaves the same way after a parse failure.",
    "A later Pantry that adds a field to this file will make this version read it as empty, the problem that kept these records out of `installed.yaml`."
   ]
  },
  {
   "id": "pr04",
   "title": "Match a manifest to the subscriptions",
   "after": [
    "pr01"
   ],
   "state": "done",
   "attempt": 1,
   "cost": 0.8418311,
   "segs": [
    [
     "write",
     10.23,
     13.73
    ],
    [
     "check",
     13.73,
     15.38
    ],
    [
     "review",
     15.38,
     19.53
    ],
    [
     "merge",
     19.53,
     23.83
    ]
   ],
   "fail": [],
   "notes": [
    "The proposal's own example manifest lists `staples: https://github.com/gxmas/pantry-catalog` with no `ref`, while the subscriptions file Pantry writes on first run follows that URL at `main`. Under the rule above, that example is a RefConflict on a fresh machine, and `sync` would change nothing for staples. The human may want a missing manifest `ref` to accept whatever ref the user follows. That would be a small change in `followedMatch`, plus one test.",
    "Code that adds catalogs later must skip repeated ToFollow names, since two short names can share one."
   ]
  }
 ]
};
