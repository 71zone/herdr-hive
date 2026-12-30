# Changelog

## [0.19.0](https://github.com/71zone/herdr-hive/compare/v0.18.0...v0.19.0) (2026-12-30)


### Features

* deliver queen notices through a queue, not the chat ([e141808](https://github.com/71zone/herdr-hive/commit/e1418080be2095fadb4dad57c7384f084e0a32c4))


### Bug Fixes

* resend dropped queen notices and clear stale notice markers ([61ba403](https://github.com/71zone/herdr-hive/commit/61ba4036815c7d2be0783d689a98482cb1355648))

## [0.18.0](https://github.com/71zone/herdr-hive/compare/v0.17.5...v0.18.0) (2026-12-25)


### Features

* refuse queen commands from bee sessions ([02bdd22](https://github.com/71zone/herdr-hive/commit/02bdd22c94cae8fb2e1dc1701ba9508c907f7f08))
* rename a bee with its history and comb ([48dbfee](https://github.com/71zone/herdr-hive/commit/48dbfeeacdd074e19466fe24f1b0c673a6b119eb))

## [0.17.5](https://github.com/71zone/herdr-hive/compare/v0.17.4...v0.17.5) (2026-12-15)


### Bug Fixes

* install without a github token or the gh cli ([568ab9b](https://github.com/71zone/herdr-hive/commit/568ab9b750d48e1e291ea3075681d965d8cef423))

## [0.17.4](https://github.com/71zone/herdr-hive/compare/v0.17.3...v0.17.4) (2026-12-14)


### Bug Fixes

* cancel interrupts a running bee by default and add hive stop ([a94b19e](https://github.com/71zone/herdr-hive/commit/a94b19ef423c0a2045d18090bda46fba33e5de6a))

## [0.17.3](https://github.com/71zone/herdr-hive/compare/v0.17.2...v0.17.3) (2026-12-14)


### Refactoring

* move the go sources into cmd/hive ([83c6b45](https://github.com/71zone/herdr-hive/commit/83c6b45dec3b0120aadc7af6b665878de5d14689))

## [0.17.2](https://github.com/71zone/herdr-hive/compare/v0.17.1...v0.17.2) (2026-12-14)


### Bug Fixes

* apply the configured model after the keeper context gate ([ac8cdd2](https://github.com/71zone/herdr-hive/commit/ac8cdd2483fbff6a806656f1a8c820c345f9e7e9))

## [0.17.1](https://github.com/71zone/herdr-hive/compare/v0.17.0...v0.17.1) (2026-12-14)


### Bug Fixes

* read the running model of omp bees and resync it ([e37992c](https://github.com/71zone/herdr-hive/commit/e37992c1aaf009cd4319b53255604b749e5990b7))

## [0.17.0](https://github.com/71zone/herdr-hive/compare/v0.16.1...v0.17.0) (2026-12-14)


### Features

* add cell add --text, routes and a delegate-first checklist ([435d109](https://github.com/71zone/herdr-hive/commit/435d109db64d9eb66a2f454290607f032b617a1c))
* add queen watch warm and burnt warnings to the keeper ([8ad4051](https://github.com/71zone/herdr-hive/commit/8ad4051d7161096f4772fa1bda3668e09e161073))

## [0.16.1](https://github.com/71zone/herdr-hive/compare/v0.16.0...v0.16.1) (2026-12-14)


### Bug Fixes

* read the agent name field in hive queens ([eec5dad](https://github.com/71zone/herdr-hive/commit/eec5dada2780a0cb799e74f6b134926c6a46ffd5))

## [0.16.0](https://github.com/71zone/herdr-hive/compare/v0.15.0...v0.16.0) (2026-12-14)


### Features

* add auto context gate with guards.context_default ([15b6d88](https://github.com/71zone/herdr-hive/commit/15b6d886a2156e25ab5579f5ad69fd0a7a6725af))
* add hive doctor with safe --fix ([e93cc59](https://github.com/71zone/herdr-hive/commit/e93cc5938179b405e9ca78d06f2c13846d9f5182))
* add hive queens and hive tell --queens ([b73277f](https://github.com/71zone/herdr-hive/commit/b73277f8a1566ac91bb7f2c5f8fd429846218256))
* add hive release for release-please repos ([3a573ad](https://github.com/71zone/herdr-hive/commit/3a573adf9fc91e72297c483fa5c77412fc34ba3d))
* add hive report markdown summary ([248f418](https://github.com/71zone/herdr-hive/commit/248f418e8f7e316c53d486d11871b96c451945fe))
* add slow cell signal and per-bee daily budgets ([7df6ff5](https://github.com/71zone/herdr-hive/commit/7df6ff57716a0f043e9a8f7a5beafd52161a65ba))

## [0.15.0](https://github.com/71zone/herdr-hive/compare/v0.14.0...v0.15.0) (2026-12-14)


### Features

* add every/at scheduler jobs to the keeper ([56359fc](https://github.com/71zone/herdr-hive/commit/56359fc8d0335b29f9c37c4fe3e4574b55bb3553))
* merge keeper messages to the queen into a digest ([4a70052](https://github.com/71zone/herdr-hive/commit/4a70052a4149e8d234dc1edb2edf1596fd8d2fc4))

## [0.14.0](https://github.com/71zone/herdr-hive/compare/v0.13.2...v0.14.0) (2026-12-13)


### Features

* run combs.setup once in each repo of a new comb ([781f5a9](https://github.com/71zone/herdr-hive/commit/781f5a9b64d7a69141c312296c1a8d04f7cdce18))


### Bug Fixes

* sync combs before dispatch, never wait in keep, explain reset ([9501014](https://github.com/71zone/herdr-hive/commit/95010145794e40f09f46ae6894fd6c25b490bbc2))

## [0.13.2](https://github.com/71zone/herdr-hive/compare/v0.13.1...v0.13.2) (2026-12-12)


### Bug Fixes

* sync detached comb worktrees and report push_unclear once per cell ([945c2eb](https://github.com/71zone/herdr-hive/commit/945c2eb2ce13d4b13258dea2ebb800a84170683f))

## [0.13.1](https://github.com/71zone/herdr-hive/compare/v0.13.0...v0.13.1) (2026-12-12)


### Bug Fixes

* import dependency commits of other bees into the target comb on --after ([ea35e09](https://github.com/71zone/herdr-hive/commit/ea35e092dd6e3aee72b11ce438b57c6a3aa67780))

## [0.13.0](https://github.com/71zone/herdr-hive/compare/v0.12.0...v0.13.0) (2026-12-12)


### Features

* serialize cells per tree, add cell --parallel and ignore pulls in push detection ([afbf661](https://github.com/71zone/herdr-hive/commit/afbf66149b0ebf6b0e0eaa34c95e608db4afb82f))

## [0.12.0](https://github.com/71zone/herdr-hive/compare/v0.11.0...v0.12.0) (2026-12-12)


### Features

* add .hive directory, hive log, signals and migrate orca ([e052a71](https://github.com/71zone/herdr-hive/commit/e052a71ca9722c564daf1f78f40abd4fcf6a4cfe))
* manage hive.yaml by commands with bee rm, list, set and config ([9759331](https://github.com/71zone/herdr-hive/commit/975933124da06596dfe3ef4f6b934c4d2af7a96a))

## [0.11.0](https://github.com/71zone/herdr-hive/compare/v0.10.0...v0.11.0) (2026-12-11)


### Features

* add bee add --arg and --thinking, status filter and read --plain ([518aae0](https://github.com/71zone/herdr-hive/commit/518aae06cb2f7bc7e6763100298e87a66980231a))


### Bug Fixes

* clearer cli messages, per-bee shared_tree and cancel --stop ([8e784aa](https://github.com/71zone/herdr-hive/commit/8e784aa3b8fa3b4ca931e3bf12708928b1564ed1))
* count commits from the base branch tip and add comb sync ([f7db842](https://github.com/71zone/herdr-hive/commit/f7db8427feb1bf94223edc917b34925a92db3042))

## [0.10.0](https://github.com/71zone/herdr-hive/compare/v0.9.0...v0.10.0) (2026-12-11)


### Features

* add context policy, cell add --json and cell list notes ([4edf7f4](https://github.com/71zone/herdr-hive/commit/4edf7f4e1dfc576e2206bf4c21aea053bf98d4ce))
* reuse combs on spawn, add comb list and gc, skip vanished child repos ([5f4acc5](https://github.com/71zone/herdr-hive/commit/5f4acc5e91399575d8619f1d22a5357e6a07496c))


### Bug Fixes

* apply model changes from hive.yaml on reset ([361f193](https://github.com/71zone/herdr-hive/commit/361f19341c019cb045ea022cf9ab76d90c408492))


### Refactoring

* route cell status and context gate through transition tables ([5078c44](https://github.com/71zone/herdr-hive/commit/5078c4449d6f26c64c3aece69a86eba0fb0abe9e))

## [0.9.0](https://github.com/71zone/herdr-hive/compare/v0.8.0...v0.9.0) (2026-12-11)


### Features

* check every comb child repo, add no-commit cells and cell done ([882d75f](https://github.com/71zone/herdr-hive/commit/882d75f95878cede3069708d76c834ed9bf06c06))

## [0.8.0](https://github.com/71zone/herdr-hive/compare/v0.7.2...v0.8.0) (2026-12-10)


### Features

* add cell resume and per-cell timeout ([acb90d5](https://github.com/71zone/herdr-hive/commit/acb90d51294b97edeb1f40ecccb144977c809c32))
* add external repos and complete cli errors ([dc38415](https://github.com/71zone/herdr-hive/commit/dc38415241fbd775040d37736f77c1888e040ab7))


### Bug Fixes

* quiet keeper push and rogue_commit false positives ([67901ea](https://github.com/71zone/herdr-hive/commit/67901eae9aaf659e210cfa0781e892c9f609ea7d))

## [0.7.2](https://github.com/71zone/herdr-hive/compare/v0.7.1...v0.7.2) (2026-12-10)


### Bug Fixes

* remove combs of meta workspaces from each owning repo ([e09bf1a](https://github.com/71zone/herdr-hive/commit/e09bf1a5adba0a185a694594f10313676a271fee))

## [0.7.1](https://github.com/71zone/herdr-hive/compare/v0.7.0...v0.7.1) (2026-12-08)


### Bug Fixes

* handle adopted queen and child-repo, gate, shared_tree ([454f92c](https://github.com/71zone/herdr-hive/commit/454f92ca58a192d421f9b7e1158a5ca94928d06d))
* skip keeper wait in eval harness and prevent test leak ([e7d242e](https://github.com/71zone/herdr-hive/commit/e7d242ea33034634feddc8db5ccf6b7e30a22c66))

## [0.7.0](https://github.com/71zone/herdr-hive/compare/v0.6.2...v0.7.0) (2026-12-08)


### Features

* add auto-answers, raw key answers, and ask inspection ([cfa99ed](https://github.com/71zone/herdr-hive/commit/cfa99ed2c78e3a355a7c1b05226f6d7d7293a950))
* add model flag and runnable gate policy eval ([2a2eef3](https://github.com/71zone/herdr-hive/commit/2a2eef3ce30c84536d114ca8de3cf9acd662101a))


### Bug Fixes

* clarify csv spec, exclude aborted cells, and answer bee asks ([ed5ebc5](https://github.com/71zone/herdr-hive/commit/ed5ebc5f318a65783827ce03c80c666f1448c88d))

## [0.6.2](https://github.com/71zone/herdr-hive/compare/v0.6.1...v0.6.2) (2026-12-08)


### Bug Fixes

* write keeper pid before startup checks ([d1a762a](https://github.com/71zone/herdr-hive/commit/d1a762a5978637d25841d40f0301a52572cdffe2))

## [0.6.1](https://github.com/71zone/herdr-hive/compare/v0.6.0...v0.6.1) (2026-12-08)


### Bug Fixes

* extend keeper start poll and switch gate experiment to agy ([963c0d1](https://github.com/71zone/herdr-hive/commit/963c0d1a29677fa2d1ff89e1b444653f2770821a))
* fall back to visible screen when blocked bee read fails ([6317426](https://github.com/71zone/herdr-hive/commit/6317426bbc05daf0fa9930b119872ca59affeb69))

## [0.6.0](https://github.com/71zone/herdr-hive/compare/v0.5.0...v0.6.0) (2026-12-08)


### Features

* add ask proxy for blocked bees ([c4302f7](https://github.com/71zone/herdr-hive/commit/c4302f7e5c2e7618480d866332fc922180138175))

## [0.5.0](https://github.com/71zone/herdr-hive/compare/v0.4.0...v0.5.0) (2026-12-08)


### Features

* add contract guards for verify, scope, commit format, size and secrets ([56d5908](https://github.com/71zone/herdr-hive/commit/56d5908d0b3e32ce5a822399fe64e03fa6584a62))
* add deterministic scenario eval suite ([7076009](https://github.com/71zone/herdr-hive/commit/7076009ced4da3723a572ad033eb2e83cf08cb66))
* add outcome eval fixture, graders, and real runner ([655ad2d](https://github.com/71zone/herdr-hive/commit/655ad2dec96c6c83b7f98bc0a38332f0246ecb71))
* add policy experiment planner and paired eval comparison ([8c0cb1c](https://github.com/71zone/herdr-hive/commit/8c0cb1cd1b03d48cb4965aa96289762496cb79fc))
* add recorded screen fixtures and eval capture helper ([a120e9f](https://github.com/71zone/herdr-hive/commit/a120e9fc16d5bd0165a017a2da2df644b017b892))
* add run guards for cancel lock, timeout, push detection, and shared tree ([9aaeb53](https://github.com/71zone/herdr-hive/commit/9aaeb538c1a6c16563ca137a98c4b36d90b3f049))
* add telemetry events and hive stats ([8252f20](https://github.com/71zone/herdr-hive/commit/8252f20a7315455958c3d52491a862c7d2d80113))
* make push guard aware of lefthook and husky ([4f84b40](https://github.com/71zone/herdr-hive/commit/4f84b40daea6209d6adc5cd12f89809351a4b8c8))


### Bug Fixes

* copy comb worktree files when running hidden tests ([d570ade](https://github.com/71zone/herdr-hive/commit/d570aded3c2723d7a46d48977743fb77c85d8df2))
* enforce push guard inside combs and add ticks_to_resolve ([f1d87ec](https://github.com/71zone/herdr-hive/commit/f1d87ece9be1af97e900f757d13a7c9ae732a35b))
* fail closed when installing lefthook guard in new or reused combs ([9111aac](https://github.com/71zone/herdr-hive/commit/9111aac037d8a1e385c4adabff997fa68e3c1fb5))
* restrict cancel lock to comb bees ([1553267](https://github.com/71zone/herdr-hive/commit/1553267bda1d3bf139008479f023c9a051235cab))
* skip nudging busy or changing bee screens ([16ed644](https://github.com/71zone/herdr-hive/commit/16ed6443163fe8d506dc7ed6b8f1251931ac6822))

## [0.4.0](https://github.com/71zone/herdr-hive/compare/v0.3.0...v0.4.0) (2026-12-06)


### Features

* add context gate and compact reset keep commands ([251af48](https://github.com/71zone/herdr-hive/commit/251af48f78569d2441441542dbd4d86083dda59f))
* add hive revive for exhausted bees ([8ca8062](https://github.com/71zone/herdr-hive/commit/8ca806224cb20e96c1977d567ff5dd21f10546fb))


### Bug Fixes

* ignore quota words in bee output ([48f9e03](https://github.com/71zone/herdr-hive/commit/48f9e0393c08f6c6d1425d285d9dae1856e53c0e))
* reload hive.yaml on every keeper pass ([3a6f42e](https://github.com/71zone/herdr-hive/commit/3a6f42e7ce52e69c0db85a0fa3b6af42af09452c))

## [0.3.0](https://github.com/71zone/herdr-hive/compare/v0.2.0...v0.3.0) (2026-12-06)


### Features

* let bees work in gitignored child repos ([5d935b8](https://github.com/71zone/herdr-hive/commit/5d935b8e1c671b01ee0caf3a950101b165a2b97e))

## [0.2.0](https://github.com/71zone/herdr-hive/compare/v0.1.1...v0.2.0) (2026-12-06)


### Features

* run the keeper as a background process ([5edda7b](https://github.com/71zone/herdr-hive/commit/5edda7bc68769aab524dfb3fa8a9c33c761bfd3b))

## [0.1.1](https://github.com/71zone/herdr-hive/compare/v0.1.0...v0.1.1) (2026-12-05)


### Bug Fixes

* align the help text columns ([23d9026](https://github.com/71zone/herdr-hive/commit/23d90267a71eebad4ef9a7c5dd014dd8989527b4))

## 0.1.0 (2026-12-05)


### Features

* add herdr-hive ([414b511](https://github.com/71zone/herdr-hive/commit/414b511817464f3a0f3bd5d69d7d18a0118b0e78))
