# Changelog

## [0.37.0](https://github.com/langchain-ai/langsmith-go/compare/v0.36.0...v0.37.0) (2027-01-01)


### ⚠ BREAKING CHANGES

* **sdk:** escape Go SDK path params and drop the CLI's end-user ID escaping

### Features

* **agent-auth:** issue agent access tokens for federated agents ([e77e0b2](https://github.com/langchain-ai/langsmith-go/commit/e77e0b2f222e79cb21858714be9c988ffc34e293))
* **agentplatform:** add, list and remove federated logins on agent environments ([aff43a1](https://github.com/langchain-ai/langsmith-go/commit/aff43a1c629183fa2aab318636bfa1354447333b))
* **agentplatform:** recognise a federated caller as its agent at the gateways ([407ed7e](https://github.com/langchain-ai/langsmith-go/commit/407ed7e3cda2b5e82a53073894f4dd7a4b59b72a))
* **annotation-queues:** delete queue items by run ID ([496b0c7](https://github.com/langchain-ai/langsmith-go/commit/496b0c7fc8013c88757f9ab1b2c5534b01edb7e6))
* **annotation-queues:** expose queue reviewers in the SDKs, CLI and MCP ([32382af](https://github.com/langchain-ai/langsmith-go/commit/32382af8946b8707ef8344322089d426ce6c9508))
* **auth,channels,sandboxdeployments,mda:** keyless runtime service accounts via proxy callback, self-thread access, and sandbox Slack unblock ([799679d](https://github.com/langchain-ai/langsmith-go/commit/799679d16e72c8f7eb1bd6c506cca102595e7681))
* **azure:** add the PROD and DEV tier to Azure data planes ([38e497f](https://github.com/langchain-ai/langsmith-go/commit/38e497f70a4417f93eb619f8b980b8189d1e3541))
* **azure:** make sandboxes opt-in on Azure BYOC data planes ([cd9db55](https://github.com/langchain-ai/langsmith-go/commit/cd9db55f3fd932fa98d861777f72496e3728b228))
* **byoc:** let GCP data planes name a customer image registry at creation ([59b944e](https://github.com/langchain-ai/langsmith-go/commit/59b944eb2272946bccbb6ce0a231dedee7f29db0))
* **byoc:** report whether a workspace's data plane serves the frontend ([1107656](https://github.com/langchain-ai/langsmith-go/commit/1107656a575c071dce4fdf4bd6d0bd11da28cb0f))
* chart thread evaluator feedback on coding agent overviews ([b4bde16](https://github.com/langchain-ai/langsmith-go/commit/b4bde16012949c459df8e6fc13aaac3614117ab4))
* **cli:** add agent-server, the LangGraph CLI ported to Go (experimental) ([c4637fd](https://github.com/langchain-ai/langsmith-go/commit/c4637fdf36f0bd260aae36d67657c6df0636f1b1))
* **cli:** add projects update-v2 and deprecate projects update ([e65ca93](https://github.com/langchain-ai/langsmith-go/commit/e65ca939235e4074d3d7a17282dee45a02f78357))
* **cli:** expose audit logs in the SDKs, CLI and MCP catalog ([e9aa011](https://github.com/langchain-ai/langsmith-go/commit/e9aa0111511ce1a1c496cb0ae239fbffe09d2c2a))
* **cli:** expose dataset versions in the SDKs, CLI and MCP catalog ([05085d3](https://github.com/langchain-ai/langsmith-go/commit/05085d30b6b5740f00cda4d1a7aeda54f3a94381))
* **cli:** expose run rule create as evaluators create-rule ([e5576bd](https://github.com/langchain-ai/langsmith-go/commit/e5576bdabf8d9b626df136f1b690c85709cc893d))
* **cli:** expose the runs users query in the SDKs, CLI and MCP catalog ([6fec5aa](https://github.com/langchain-ai/langsmith-go/commit/6fec5aad4a8f308cb3f4c2fb10e5d818b7dc3494))
* **cli:** list and call Tool Gateway MCP tools with `langsmith tools` ([2e84004](https://github.com/langchain-ai/langsmith-go/commit/2e84004eed82aa222652ee6630567bf76b07e519))
* **cli:** read projects and experiments from GET /api/v2/sessions ([76840ec](https://github.com/langchain-ai/langsmith-go/commit/76840ecb72b8f16bab4780f35eca5c1d675e397e))
* **cli:** warn on projects delete output change and deprecated datasets splits create ([e51b142](https://github.com/langchain-ai/langsmith-go/commit/e51b142253426319f39c109fb17c1a989236bd0a))
* **connector:** add an allow-only relay policy ([c75d649](https://github.com/langchain-ai/langsmith-go/commit/c75d649ff538fc86ed19cdfa938c5badb80be6a7))
* **datasets:** publish example_filter in the API docs, SDKs and /info ([474f045](https://github.com/langchain-ai/langsmith-go/commit/474f045eb01ccba866cdd3aa73023c70a7ff1a4e))
* **deprecation:** require a migration guide link on every new deprecation ([5d64274](https://github.com/langchain-ai/langsmith-go/commit/5d64274d5f8b35460acc6d0947357a59548a38af))
* **fleet:** return each agent's tracing project from the Fleet agents API ([ae48daa](https://github.com/langchain-ai/langsmith-go/commit/ae48daa2b7702aace1bad4f03aa471b3a7e1600e))
* **fleet:** show agents shared across workspaces ([2d8c695](https://github.com/langchain-ai/langsmith-go/commit/2d8c69514438e7f09ef9a80c37a0777761ff731e))
* **gateway:** serve hosted Chat's model in OpenAI's fast mode ([c4f60f3](https://github.com/langchain-ai/langsmith-go/commit/c4f60f34a92e3500d75b3cd6c9e48c91b26c4237))
* **ingest:** tag multipart PATCH extra samples by tenant and SDK ([09ed5ec](https://github.com/langchain-ai/langsmith-go/commit/09ed5ec3f19b8a189c847bbf8dd8dce7e67e4768))
* **mda:** deploy records, subscribes and keeps only the GitHub orgs a channel names ([843deb8](https://github.com/langchain-ai/langsmith-go/commit/843deb895c29e529ba9b84d5bba7a7d14defb9b7))
* **mda:** let langsmith mda deploy have LangSmith create the Slack app ([4e502c4](https://github.com/langchain-ai/langsmith-go/commit/4e502c45b3dcc582cb9a4e081cb98c6d9a8e1fb2))
* **mda:** preserve Agent Server thread retention settings ([8a99215](https://github.com/langchain-ai/langsmith-go/commit/8a99215c5d747c614f5e26d3d92f706572202b3f))
* **mda:** standardize the coding-agent prompt for managed agents ([da4a68d](https://github.com/langchain-ai/langsmith-go/commit/da4a68d3082428ef22c71c0cc5cedfb97cc9dae9))
* **mda:** use Agent Auth for Studio GitHub setup behind feature flag ([4be35a5](https://github.com/langchain-ai/langsmith-go/commit/4be35a5a98dfe9e2d482cee344a2209643d9a682))
* **redaction:** persist project redaction settings and ignore rule paths ([858e026](https://github.com/langchain-ai/langsmith-go/commit/858e0268ff2ae74564f3c501fa95b31334b2c6b4))
* **sandbox-deployments:** share one sandbox per environment and run task tools on the platform ([cc8af68](https://github.com/langchain-ai/langsmith-go/commit/cc8af687f73060eec6fd8c9a5fb9979b6da0c275))
* **sandboxdeployments:** cut over poorwill public API to thread events, dotted SSE, flat metadata, and RFC 7807 errors ([7567c9e](https://github.com/langchain-ai/langsmith-go/commit/7567c9e66d1c73621d6719047f25c9a9560b95a8))
* **sandboxes:** 7-day sandbox memory lifetime, enforced per workspace by flag, warn-only by default ([3044ff2](https://github.com/langchain-ai/langsmith-go/commit/3044ff205b744576ac0d10dccbbf71b00d72b421))
* **sandboxes:** add detached command start with keep-alive and signed exit webhooks ([4b869e9](https://github.com/langchain-ai/langsmith-go/commit/4b869e957a5e9390715e58b70a9116da0bed1a8d))
* **sandboxes:** run a startup command on every boot without memory ([a2bf27a](https://github.com/langchain-ai/langsmith-go/commit/a2bf27a518eaa354931fecc41026f7bd515d2c61))
* **sandboxes:** serve download links from a stored copy behind a 16-character token ([b895af3](https://github.com/langchain-ai/langsmith-go/commit/b895af30f405d8cc2653d4d93d85beb84fe07853))
* **sandboxes:** support shared RWX mounts for CladeFS volumes ([dd653cd](https://github.com/langchain-ai/langsmith-go/commit/dd653cd590b7f11c769bb6e567e7b7cb751aaeec))
* **saved-views:** add a cursor-paginated v2 list of a project's saved views ([2f4dc49](https://github.com/langchain-ai/langsmith-go/commit/2f4dc49ec9e18a8f6477f4456c7aba4ea4315673))
* show elapsed duration in the Threads table ([25f1729](https://github.com/langchain-ai/langsmith-go/commit/25f17290d07463316924d82591e7b91902134d03))
* **tracing:** expose custom views in the CLI ([c0bc6d1](https://github.com/langchain-ai/langsmith-go/commit/c0bc6d1ec60c1fb99a6619b16ab6b63ec79bc824))


### Bug Fixes

* **agent-auth:** keep connect links right when a principal has several accounts ([c1b3b7d](https://github.com/langchain-ai/langsmith-go/commit/c1b3b7dd2eb6ad13ac426c719c34277c369c9ed8))
* **cli:** accept --output on generated commands ([429b6e0](https://github.com/langchain-ai/langsmith-go/commit/429b6e07ff100e0f7a590ae33a37c3efb7410b06))
* **cli:** do not expand shell env vars when reading LangSmith credentials from .env ([629c435](https://github.com/langchain-ai/langsmith-go/commit/629c435a0f96f05821d642215c199896b3803815))
* **cli:** look up run projects for examples create --from-run instead of reading v1 ([67b7c18](https://github.com/langchain-ai/langsmith-go/commit/67b7c180abb81266dc9f7570123e80d28ae8ca49))
* **cli:** page list commands when --limit exceeds the server page cap ([db9b670](https://github.com/langchain-ai/langsmith-go/commit/db9b670735ae64eda26e0f6dab29e24f1f48f49d))
* **feedback:** keep presigned feedback tokens working after the run leaves Redis ([8524310](https://github.com/langchain-ai/langsmith-go/commit/85243109a2b9d6e0920d4e300447c12ea08340d4))
* **fleet:** enforce ownership, inventory, and grant cleanup boundaries ([51b3fa2](https://github.com/langchain-ai/langsmith-go/commit/51b3fa210a727bdeac2be336c6f8921c1a11ac15))
* **gateway:** block workspace secrets sent outside their allowed hosts by default ([c15237d](https://github.com/langchain-ai/langsmith-go/commit/c15237df838012d2e8b4aca42fa370cd3eb3c52f))
* **mda:** ask Agent Auth for GitHub repositories only when the channel names some ([8e045d1](https://github.com/langchain-ai/langsmith-go/commit/8e045d19019510322d1306230d9b39706473b304))
* **mda:** give the GitHub App report more time than other Agent Auth requests ([734e9ac](https://github.com/langchain-ai/langsmith-go/commit/734e9ac6ffbd0afb9532f0aa05c38fc376e83e94))
* **mda:** on the Channel Service, record and subscribe only MDA_GITHUB_APP_INSTALLATION_ID's GitHub installation when it's set ([bfbf99f](https://github.com/langchain-ai/langsmith-go/commit/bfbf99fc77fcf8ec25cc1c4dce64b2913b9e631a))
* **mda:** raise deepagents and langchain-openai floors for gateway prompt caching ([56d60b5](https://github.com/langchain-ai/langsmith-go/commit/56d60b54a095b2d1a2181d902a0f2e50ef203119))
* **mda:** stop retrying revoked LangSmith profile refresh tokens ([70a442b](https://github.com/langchain-ai/langsmith-go/commit/70a442be259d1f9e3dd4b09051c32b4553749276))
* **mda:** sync Go CLI dependency minimums with the Rust crate ([2baa659](https://github.com/langchain-ai/langsmith-go/commit/2baa659e67a8f744fa5d75ec55c04738777ce2a6))
* **robin:** stream global image build scripts ([6d3133b](https://github.com/langchain-ai/langsmith-go/commit/6d3133bbdc2b7121c05b839ead13a926db8d9fe6))
* **sdk:** accept 204 and empty bodies on Go SDK methods that expect a result ([5fa69b9](https://github.com/langchain-ai/langsmith-go/commit/5fa69b93edf8da8068bc1631a4d9d78b977b84f8))
* **sdk:** escape Go SDK path params and drop the CLI's end-user ID escaping ([5b7f6f9](https://github.com/langchain-ai/langsmith-go/commit/5b7f6f979adff23b78c3e27ffa66626f70d5d2f6))
* **sdk:** escape path params in the Go SDK's queue reviewer and dataset version methods ([e3a25df](https://github.com/langchain-ai/langsmith-go/commit/e3a25dff83830852fb913de2417e30ab4c53ff10))


### Chores

* **deps:** bump github.com/odvcencio/gotreesitter from 1.0.0-rc.2 to 1.0.0-rc.4 in /sdks/go ([a54945f](https://github.com/langchain-ai/langsmith-go/commit/a54945f0a8a05f028d79f3e2bbabadfe6df5eecb))
* **deps:** bump the minor-and-patch group across 2 directories with 9 updates ([b4a8b15](https://github.com/langchain-ai/langsmith-go/commit/b4a8b15a0365b2ad44803d503110defa9c61c3cb))


### Documentation

* **runs:** document v2 runs query time bounds and 401-day limit ([a039d9c](https://github.com/langchain-ai/langsmith-go/commit/a039d9cbc5b358f72bdf342f7777620f508c5ca8))
* **sandboxes:** backtick placeholder URLs in API field descriptions ([1ebf988](https://github.com/langchain-ai/langsmith-go/commit/1ebf988aadb79dd72c3797cb522d7b3551150996))
* use v2 filters in query API references ([ce0138e](https://github.com/langchain-ai/langsmith-go/commit/ce0138e371fc16f0c91d476f0d9235ddd66d587a))

## [0.36.0](https://github.com/langchain-ai/langsmith-go/compare/v0.35.1...v0.36.0) (2026-12-16)


### ⚠ BREAKING CHANGES

* **annotation-queues:** items.list returns ItemsBidirectionalCursorGetPagination instead of ItemsCursorGetPagination in Python, TypeScript and Go
* **runs:** cursor-paginate GET /v2/traces/{trace_id}/runs [closes LSO-5055]

### Features

* add cursor-paginated workspaces listing ([bc87f2d](https://github.com/langchain-ai/langsmith-go/commit/bc87f2d8c0cd7e7b70b90d07ceeb14c9f266addc))
* **annotation-queues:** expose previous_cursor on items.list pages ([be791e8](https://github.com/langchain-ai/langsmith-go/commit/be791e8634b8c3cba18aaa64b73c69f5726ade41))
* **annotation-queues:** items.list returns ItemsBidirectionalCursorGetPagination instead of ItemsCursorGetPagination in Python, TypeScript and Go ([be791e8](https://github.com/langchain-ai/langsmith-go/commit/be791e8634b8c3cba18aaa64b73c69f5726ade41))
* **annotation-queues:** let backward item lists start from the end ([a3b89c1](https://github.com/langchain-ai/langsmith-go/commit/a3b89c1efa1d0a0b14a2005c74c6310e3c4dbbf4))
* **byoc:** accept a custom hostname for Azure data planes ([ed08986](https://github.com/langchain-ai/langsmith-go/commit/ed08986a3a35ed4088147d59332168929a3565dc))
* **byoc:** serve GCP data planes at a customer hostname ([71c6f14](https://github.com/langchain-ai/langsmith-go/commit/71c6f14f696aff238a9a282eb34125ed22b4502d))
* **byoc:** set an AWS custom domain on data plane creation ([c246a1f](https://github.com/langchain-ai/langsmith-go/commit/c246a1f9cba75c96a9beaa1fae70e959c6dacea1))
* **byoc:** show GCP custom domain DNS records in the API and UI ([403cfbe](https://github.com/langchain-ai/langsmith-go/commit/403cfbe3eb734ef0eea03bbb8bf0d58cb5a77d55))
* **charts:** record and show dashboard creators ([2221342](https://github.com/langchain-ai/langsmith-go/commit/222134207e5d1dacb9311d153e214b57cca00f1b))
* **cli,mcp:** let agents create tracing projects ([0d84e7f](https://github.com/langchain-ai/langsmith-go/commit/0d84e7f605f5cc458817de78d0baadb0c0ba3241))
* **cli:** accept --skill to tag usage by agent skill ([3e7cadd](https://github.com/langchain-ai/langsmith-go/commit/3e7cadd534191ac942b8bf77500a990f91500cd1))
* **cli:** add --dry-run to every delete command ([85392cc](https://github.com/langchain-ai/langsmith-go/commit/85392cc495f63bbcd1174e151def3e00311fcdaf))
* **cli:** add a topic index and per-topic output to docs agents ([8eb7234](https://github.com/langchain-ai/langsmith-go/commit/8eb7234d38c67cdabb5debe3d2ac353efa788ccc))
* **cli:** add workspace-secrets commands ([eaca880](https://github.com/langchain-ai/langsmith-go/commit/eaca8809b85234246c276cfa7b65ac365bdecce6))
* **cli:** expose organization model prices in the SDKs, CLI and MCP catalog ([2fe7851](https://github.com/langchain-ai/langsmith-go/commit/2fe7851060804c3334bd50efe7217ca22f5db5ad))
* **cli:** expose project end users in the SDKs, CLI and MCP catalog ([0b57165](https://github.com/langchain-ai/langsmith-go/commit/0b5716538c1e526799bd9f98086f83fa1cdd6894))
* **cli:** expose prompt repos and commits in the CLI and MCP catalog ([75af7d0](https://github.com/langchain-ai/langsmith-go/commit/75af7d051f3b8fc5a1d917f43d8b84ff4635575b))
* **cli:** expose user groups in the SDKs, CLI and MCP catalog ([60cfcbb](https://github.com/langchain-ai/langsmith-go/commit/60cfcbbf5eb053ce0b7a985a40e59d4b85a38e7d))
* **cli:** hint langsmith setup when a coding agent has no LangSmith skills ([9261808](https://github.com/langchain-ai/langsmith-go/commit/9261808189b95394a75969821239b47b177eeb60))
* **cli:** page trace runs by cursor on v2 ([9cdd406](https://github.com/langchain-ai/langsmith-go/commit/9cdd406ec7fe1ee4db4cb7174110688a05b3fd36))
* **cli:** re-implement the mda CLI as `langsmith mda` ([dfb6265](https://github.com/langchain-ai/langsmith-go/commit/dfb62654a68eec3adbdda9793decba31ef04b1a3))
* **cli:** report whether the calling agent has the LangSmith skills installed ([400e6c3](https://github.com/langchain-ai/langsmith-go/commit/400e6c3fddb6cb175a93e9e7c56936abe78f9d6d))
* **cli:** say how to upgrade when a request hits a plan limit ([3c2cb00](https://github.com/langchain-ai/langsmith-go/commit/3c2cb009ef36ee4fe60fec6e57cd959944869193))
* **cli:** show traces `traces messages` skipped ([f12c933](https://github.com/langchain-ai/langsmith-go/commit/f12c9339f9223805e93a73ba567a7cb4bea111f5))
* **cli:** stream SQL query results as they arrive ([36fcc53](https://github.com/langchain-ai/langsmith-go/commit/36fcc53f33011143e1a9250ed5fac727ec7cc338))
* **cli:** warn on renamed generated flags and v1-only run reads ([0ca950b](https://github.com/langchain-ai/langsmith-go/commit/0ca950b7a05f38dac8fbe63a50fc0038ac92807d))
* **data-planes:** let BYOC customers set the sandbox host pool size on AWS ([a662755](https://github.com/langchain-ai/langsmith-go/commit/a6627553c4b735c3e9ca8a0c6914b17906e0adbf))
* **evaluators:** create raven-1 trajectory model evaluators in one API call ([6749c22](https://github.com/langchain-ai/langsmith-go/commit/6749c227294e452cd9ef2ec1318f132bae0a138c))
* **fleet:** publish agent and thread operations and generate them in the SDKs ([6385e67](https://github.com/langchain-ai/langsmith-go/commit/6385e67c1860c9b3e0fa16803cc5eb5403be14ff))
* record which rule added each annotation queue item ([37059ea](https://github.com/langchain-ai/langsmith-go/commit/37059ea6bbfa8a48963ba1735673eaff2dd6065b))
* **run-rules:** turn off rules whose saved filter SmithDB rejects [closes LSO-5316] ([f64dabd](https://github.com/langchain-ai/langsmith-go/commit/f64dabd9f90a20b9e61e55304f1c62b9dfa96414))
* **runs:** cursor-paginate GET /v2/traces/{trace_id}/runs [closes LSO-5055] ([ae5c261](https://github.com/langchain-ai/langsmith-go/commit/ae5c26102b23dcf982fcbb230bd1243cfd6b1127))
* **sandboxes:** configurable refresh interval for bucket mounts ([d181385](https://github.com/langchain-ai/langsmith-go/commit/d181385307cc139b32bff2190f093b6d797c3a20))
* **sandboxes:** support regional endpoints for GCS mounts ([953efc6](https://github.com/langchain-ai/langsmith-go/commit/953efc6b657a6148e30f81052ae3ba08d2153b64))
* **sessions:** add Go v2 project delete routes ([63dcb9d](https://github.com/langchain-ai/langsmith-go/commit/63dcb9d517535244fe417f522aefc4d53b3fab12))
* **smithdb:** support PostgreSQL extended queries in the gateway ([711d292](https://github.com/langchain-ai/langsmith-go/commit/711d2920f6bcce95d87bf8f653d8f734ce5bddb7))
* **tracing:** allow read-only API calls from trace custom views ([2d74051](https://github.com/langchain-ai/langsmith-go/commit/2d7405144b2c2241cf7413829f2c0a7d483efd82))


### Bug Fixes

* **cli:** hint at an old server when a generated command gets a 404 ([3acbb0b](https://github.com/langchain-ai/langsmith-go/commit/3acbb0b197a3c8d630f78c4e0adab471d71f8ee7))
* **cli:** keep API nulls in explorer rows loaded after the first page ([6636470](https://github.com/langchain-ai/langsmith-go/commit/6636470a6afce0f25cb2765258bc647ca1473b11))
* **cli:** keep example metadata and null fields on dataset upload ([499d744](https://github.com/langchain-ai/langsmith-go/commit/499d744ecd051cbd59e03c294988116c2caa0b8f))
* **cli:** pass value flags to hasHelpFlag in escapeGeneratedPathArgs ([1d3b93f](https://github.com/langchain-ai/langsmith-go/commit/1d3b93fb53bbd2191a8b382c0db4aefc5c0715b1))
* **cli:** print [] instead of null for empty lists ([f2ad503](https://github.com/langchain-ai/langsmith-go/commit/f2ad5039be06898563138f9d251c7f3a55dcb407))
* **cli:** retry v2 queries with a shorter window when the server rejects it as too long ([de0d871](https://github.com/langchain-ai/langsmith-go/commit/de0d8715c271115481537437d7ad3347d251265f))
* **cli:** say what to try when trace get can't find a trace ([2744773](https://github.com/langchain-ai/langsmith-go/commit/2744773958cc9c3e77eeae7cac6099398ba94a2e))
* **cli:** show the feedback hint after any failed command ([4bbb5dc](https://github.com/langchain-ai/langsmith-go/commit/4bbb5dc1b719fd1b284ab36ceaf4810a02b421dc))
* **cli:** use one name per command in help and generated operations ([184879c](https://github.com/langchain-ai/langsmith-go/commit/184879c87744cc1e075dffc0ed7923c2be466a26))
* **cli:** warn about the Jan 11 brownouts on examples create --from-run ([4edc3bd](https://github.com/langchain-ai/langsmith-go/commit/4edc3bd0796d1f269da7b8e1a09025c576cd99b0))
* **cli:** write --output files in any format and page past server limit caps ([b9173c8](https://github.com/langchain-ai/langsmith-go/commit/b9173c84690d154425eb474e2cf06667476ae135))
* **sdk:** keep null values inside maps in Go SDK request bodies ([6bbe86e](https://github.com/langchain-ai/langsmith-go/commit/6bbe86ea69c7f7d6f5fefc5f1bb63fcbdbf0e8ac))


### Chores

* **deps:** bump gjson and x/sys in the Go modules ([c1f4b30](https://github.com/langchain-ai/langsmith-go/commit/c1f4b3061cd97d18e7568c72eaf4ec6aff537386))
* **deps:** bump the minor-and-patch group across 2 directories with 11 updates ([2714f16](https://github.com/langchain-ai/langsmith-go/commit/2714f16faecf1f5b5ab5a2be663b0eff5e9f7a1e))


### Documentation

* **sql:** describe the SQL dialect for query_sql and sql query ([f2df403](https://github.com/langchain-ai/langsmith-go/commit/f2df403250f200740709f20361ee81af380a0399))


### Refactors

* **go:** apply Go 1.27 go fix modernizers to infra-owned and soft-owned code ([41c7eb1](https://github.com/langchain-ai/langsmith-go/commit/41c7eb11911894a0e016e1feb9de6abc7d3bc5d9))


### Build System

* **deps:** bump the minor-and-patch group across 2 directories with 4 updates ([69c99b1](https://github.com/langchain-ai/langsmith-go/commit/69c99b12ece0275a03ec2c81acb0a519c2b67609))
* upgrade Go to 1.27.5 everywhere ([678f50d](https://github.com/langchain-ai/langsmith-go/commit/678f50d16d11314491777c3d35f9b0a3a9109cf1))

## [0.35.1](https://github.com/langchain-ai/langsmith-go/compare/v0.35.0...v0.35.1) (2026-12-07)


### Features

* add Azure OpenAI as a decision-model provider ([5a9659f](https://github.com/langchain-ai/langsmith-go/commit/5a9659f4ddfeddb3c3fb8b426262097cad1ba81d))
* **deprecation:** move the v1 SaaS sunset to Feb 15, 2027 ([5361c0e](https://github.com/langchain-ai/langsmith-go/commit/5361c0e845338ac26ee6012c9cdc08bbbbff4517))
* **sandboxes:** publish the sandbox architecture field ([4927d8b](https://github.com/langchain-ai/langsmith-go/commit/4927d8b06d428dcae7149b2fec269591fc936287))


### Bug Fixes

* **annotation-queues:** restore legacy single-review completion for service accounts ([5ee3127](https://github.com/langchain-ai/langsmith-go/commit/5ee3127015207ff4733f37131ad472466c2f0a37))

## [0.35.0](https://github.com/langchain-ai/langsmith-go/compare/v0.34.0...v0.35.0) (2026-12-04)


### ⚠ BREAKING CHANGES

* **cli:** sandboxes ssh-setup adds the key instead of overwriting authorized_keys

### Features

* **annotation-queues:** record finals as feedback on the item's run ([00c9c5f](https://github.com/langchain-ai/langsmith-go/commit/00c9c5fbec9d3e8bb2a19800978b15d4bb76eca8))
* **annotation-queues:** separate Disagreed from Completed in the review sidebar and queue Overview ([a5cf9d6](https://github.com/langchain-ai/langsmith-go/commit/a5cf9d671d4e1c7a3c0600b22870c31db230d343))
* **authz:** switch checks to the renamed permissions [resolves ENT-2053] ([3bd4176](https://github.com/langchain-ai/langsmith-go/commit/3bd4176c678c52646976ac69badaf9b0a6cfe284))
* **cli:** add replay to re-run failed production traces against a fix ([c8d8688](https://github.com/langchain-ai/langsmith-go/commit/c8d868835029cf253a6c8fb3914dd94eac60b561))
* **custom-apps:** generate the Go SDK for custom apps and add `langsmith apps get` ([a67e066](https://github.com/langchain-ai/langsmith-go/commit/a67e066700f803a699557d773f9dbb31cefb4acd))
* **mcp:** let agents set up online evaluation and automation rules ([689ac84](https://github.com/langchain-ai/langsmith-go/commit/689ac8488c4fe58f1d896caaed0f68314ba0b054))
* **sql:** stream SQL query results on request ([93eb0a5](https://github.com/langchain-ai/langsmith-go/commit/93eb0a5d1080c142c30e0d61d7aa3f503f156b69))


### Bug Fixes

* **cli:** sandboxes ssh-setup adds the key instead of overwriting authorized_keys ([bc1e781](https://github.com/langchain-ai/langsmith-go/commit/bc1e781f076316e5dda8d69ff594e76a9721fd3b))
* **sandbox:** verify proxy callbacks against LangSmith's sandbox callback keys, and refuse user tokens signed with them ([76a037f](https://github.com/langchain-ai/langsmith-go/commit/76a037fd1c26d3095fb16887fad3544fa8abee2c))
* **sdk-python,sdk-go:** close dead sandbox tunnel sessions via yamux keepalive ([c35b391](https://github.com/langchain-ai/langsmith-go/commit/c35b3912e9128ddd0f3642bfec7c4827366e216f))
* **sdk:** don't retry datasets clone ([619d8b1](https://github.com/langchain-ai/langsmith-go/commit/619d8b1109f76525e59f825fc3eb6b427f96630e))


### Chores

* **deps:** bump six Go SDK dependencies ([8c5e9d9](https://github.com/langchain-ai/langsmith-go/commit/8c5e9d9663b144e0a9a5c7e100707f08f14b0a32))


### Documentation

* document v2 query filter syntax ([970fe0a](https://github.com/langchain-ai/langsmith-go/commit/970fe0a63c600c274fc06218f0e1776048199fe3))

## [0.34.0](https://github.com/langchain-ai/langsmith-go/compare/v0.33.1...v0.34.0) (2026-12-02)


### ⚠ BREAKING CHANGES

* **cli:** add --wait and --timeout to sandboxes create and start
* add cursor-paginated workspace secrets listing

### Features

* accept cancelled run status in readers ([cc607e3](https://github.com/langchain-ai/langsmith-go/commit/cc607e3e7f06de0487780a5354eee50a2fb040be))
* add cursor-paginated workspace secrets listing ([923b09c](https://github.com/langchain-ai/langsmith-go/commit/923b09c0206f4de48a2be6fe911edaa0356990c5))
* **annotation-queues:** add open and waiting_on_others item lists ([65326b0](https://github.com/langchain-ai/langsmith-go/commit/65326b0adf8579dbce4652b03c0685929aff5054))
* **annotation-queues:** list a queue's reviewers with their progress ([318c221](https://github.com/langchain-ai/langsmith-go/commit/318c2212856d8b805618f7df6242cac2e4e49498))
* **cli:** add --if-not-exists to datasets, prompt and agents create ([955ff52](https://github.com/langchain-ai/langsmith-go/commit/955ff524395292caa192bbad988184e7770b94aa))
* **cli:** add --json as shorthand for --format json ([5bb9f81](https://github.com/langchain-ai/langsmith-go/commit/5bb9f8108cd7b2e9cca0aa648e3310a60ba59254))
* **cli:** add --wait and --timeout to sandboxes create and start ([c22581b](https://github.com/langchain-ai/langsmith-go/commit/c22581bc70ab26aa7323776743c178794e55cc14))
* **cli:** add `langsmith gateway wrap` and `gateway models` for the LLM Gateway ([5a67eb2](https://github.com/langchain-ai/langsmith-go/commit/5a67eb267395537cb315001cf7d20e6e8bf48f52))
* **cli:** create examples from runs (ADX-439) ([85e7635](https://github.com/langchain-ai/langsmith-go/commit/85e76358cd4b362b9daf7818d971dd9965c11250))
* **cli:** experiments compare (ADX-438) ([7822472](https://github.com/langchain-ai/langsmith-go/commit/78224720f5f29b5dded4b7a5ae6a6554f5510547))
* **cli:** experiments run (ADX-437) ([7d8cf83](https://github.com/langchain-ai/langsmith-go/commit/7d8cf83be9f86a17f24542b6eebef28718d8137e))
* **cli:** expose sandbox memory, lifecycle, snapshot, volume and file options ([7bb6894](https://github.com/langchain-ai/langsmith-go/commit/7bb68948b362c10ea600fe9e1ce6f063e558fbd7))
* **cli:** map errors to distinct exit codes, opt-in until 1.0 ([a064cf9](https://github.com/langchain-ai/langsmith-go/commit/a064cf97b6bbff230bdd600dad5706ff49db03cb))
* **cli:** name the fix command in not-found, workspace and 403 errors ([82169eb](https://github.com/langchain-ai/langsmith-go/commit/82169eb6815dec2c50a723d48847d49d3253004d))
* **cli:** stderr notes for active profile, truncated lists and default time window ([ae2b849](https://github.com/langchain-ai/langsmith-go/commit/ae2b84931dd7a5cf7e5a83f18d0e1398cc297b77))
* **cli:** trace MCP servers through a langsmith mcp proxy ([6241b31](https://github.com/langchain-ai/langsmith-go/commit/6241b31a11b9b7074a2426e78a8cf90562fd1f32))
* **cli:** upload whole evaluator files and sandbox code evaluators ([fc6275d](https://github.com/langchain-ai/langsmith-go/commit/fc6275d3084c4763a44d66c5e0fba6755b0dd00e))
* Context Hub stores binary and large files, and Git mirrors ([c6cc172](https://github.com/langchain-ai/langsmith-go/commit/c6cc172282c14ed791ae43db148801dbef699a54))
* **custom-apps:** answer custom apps errors with problem details ([7586e25](https://github.com/langchain-ai/langsmith-go/commit/7586e256d0753cff6759697d721283352eee6132))
* **evaluators:** add a trajectory evaluator type for raven-1 ([52ba85c](https://github.com/langchain-ai/langsmith-go/commit/52ba85c056574b3373cc09777f1c1b4bba178ec9))
* **feedback:** delete feedback from Go ([d45b1ed](https://github.com/langchain-ai/langsmith-go/commit/d45b1edf942b5915ba065b9fc1523a72ebe32189))
* **gateway:** support Gemini explicit context caching (cachedContents) ([a119616](https://github.com/langchain-ai/langsmith-go/commit/a119616f24d16a47beb9570e4a2ea075201f370e))
* **gateway:** support Vertex embeddings ([264a212](https://github.com/langchain-ai/langsmith-go/commit/264a212bc6fa452dd54b2b0dbf1ddde016235e2b))
* **gateway:** support Vertex predict embeddings ([b3e850b](https://github.com/langchain-ai/langsmith-go/commit/b3e850b3190f71abbf2aee89bb189d110a1a3a6e))
* **runs:** expose inserted_at on V2 run and comparison reads ([eb41c81](https://github.com/langchain-ai/langsmith-go/commit/eb41c810ebad21573936629ad101e86f18e05d0c))
* **sandboxes:** publish command and network log OpenAPI contracts ([2ee565d](https://github.com/langchain-ai/langsmith-go/commit/2ee565de6c2497dcdcb41e647066135474944ac8))
* **sdk:** generate organization data planes ([df701be](https://github.com/langchain-ai/langsmith-go/commit/df701be9109cc697cfcca5d7e0ca144a63f2b9a0))
* **sdks:** build sandbox snapshots from a local Dockerfile in the Go SDK and CLI ([3406937](https://github.com/langchain-ai/langsmith-go/commit/3406937da920478fb575f3403ccbfa8316ff0a21))


### Bug Fixes

* **cli:** error on unknown subcommands (ADX-435) ([4edfb8a](https://github.com/langchain-ai/langsmith-go/commit/4edfb8a54c277c2084f6041acf30aa6991a597db))
* **cli:** find trace get's project through v2, not the deprecated v1 runs query ([6e84226](https://github.com/langchain-ai/langsmith-go/commit/6e8422642473ef475667abf732f307840ff54de7))
* **cli:** install the LangChain skills in langsmith setup ([04b41eb](https://github.com/langchain-ai/langsmith-go/commit/04b41eb71bad60169abcbb50c9788adf6e3ec1db))
* **cli:** require --yes for every destructive command (ADX-440) ([746b3f7](https://github.com/langchain-ai/langsmith-go/commit/746b3f77cb9d7190a80dd766ab9001976cf09e86))
* gate sandbox nested virtualization behind an entitlement ([d5b5fbd](https://github.com/langchain-ai/langsmith-go/commit/d5b5fbd495904cbbed3900afc4dfabf5199cbe72))
* **go:** write the workspace-required auth error as problem details ([d0e194f](https://github.com/langchain-ai/langsmith-go/commit/d0e194f575e62bf0f9cda7cf787b65c788127c51))
* **langsmith-go:** price Bedrock cache-write tokens ([9a49f40](https://github.com/langchain-ai/langsmith-go/commit/9a49f40316afe4af5fcc9de726eeca172481733a))
* **traceanthropic:** keep every block type in streamed completions ([6b825a7](https://github.com/langchain-ai/langsmith-go/commit/6b825a7aa5b5be353d0d1ee7572ffa359989015e))


### Refactors

* **cli:** move the CLI's code into the Go SDK module ([e672053](https://github.com/langchain-ai/langsmith-go/commit/e672053fefa0799848b61d2eb92df461431e6674))

## [0.33.1](https://github.com/langchain-ai/langsmith-go/compare/v0.33.0...v0.33.1) (2026-11-20)


### Features

* **annotation-queues:** return agreement on the items list and count ([d75c9dc](https://github.com/langchain-ai/langsmith-go/commit/d75c9dc2cf367588c7e42b5141245f4e157005d8))
* **annotation-queues:** set and clear a final answer on a completed item ([40560a9](https://github.com/langchain-ai/langsmith-go/commit/40560a9540be7b1cdd2a066fa82813d977f466ee))
* **connections:** accept OAuth bearer tokens from connectors ([4adf996](https://github.com/langchain-ai/langsmith-go/commit/4adf996b8311391d216ba42ffdcc618c174b6567))
* **host:** chart Postgres out-of-memory restarts for Cloud SQL deployments ([2686488](https://github.com/langchain-ai/langsmith-go/commit/26864881b21ab49ccbb228c5e63c9b36f5892d8c))
* let LangSmith MCP agents report product feedback ([6f0932b](https://github.com/langchain-ai/langsmith-go/commit/6f0932b13f6515d8a52668527abaf9862e2a2abd))
* **runs:** add stride to /v2/threads/stats and return thread feedback stats ([c5e4f8d](https://github.com/langchain-ai/langsmith-go/commit/c5e4f8d1719bc815719a27e0671bc37d239a5e22))
* **sdk:** add sandbox volumes, batch delete and usage to the SDKs ([53f965c](https://github.com/langchain-ai/langsmith-go/commit/53f965cc33c1414bb660c2b05eaabdb16840ae7d))
* **sdk:** generate workspace resource tag keys and values ([b1ace42](https://github.com/langchain-ai/langsmith-go/commit/b1ace42f95797cc03178b0d42d182bd567fba7a7))


### Bug Fixes

* **run-rules:** apply all filters together in GET /runs/rules ([dd36ad5](https://github.com/langchain-ai/langsmith-go/commit/dd36ad538cfba0153bb1a447b6663e2112e5b1fa))
* **run-rules:** return backfill_id on create and list every outcomes page in backfill logs ([1a70022](https://github.com/langchain-ai/langsmith-go/commit/1a70022893d76256ed662f0bd8c96af57e0904c5))
* **runs:** gate standard runs/query page limits behind FF_RUNS_QUERY_PAGE_LIMITS [closes LSO-5052] ([846a774](https://github.com/langchain-ai/langsmith-go/commit/846a77475bebdd989d36c7269bd44d232c4a3af6))
* **runs:** name the /runs/stats response and gate problem-details 422s [closes LSO-5054] ([ff5f944](https://github.com/langchain-ai/langsmith-go/commit/ff5f9443b97b2331eec110f8a54bb051e014f377))


### Documentation

* **runs:** mark POST /v2/traces/query as a read [closes LSO-5053] ([dace1e0](https://github.com/langchain-ai/langsmith-go/commit/dace1e0eb9eb0257c008c4c857039580f6834929))

## [0.33.0](https://github.com/langchain-ai/langsmith-go/compare/v0.32.0...v0.33.0) (2026-11-17)


### ⚠ BREAKING CHANGES

* **api:** return the full workspace from create and rename

### Features

* **annotation-queues:** return rubric keys from the queue list behind include_rubric_keys ([eb30caf](https://github.com/langchain-ai/langsmith-go/commit/eb30caf5d70c83cf69c76c32d83af9e27ea2a41b))
* **cli:** expose feedback list and create ([729289f](https://github.com/langchain-ai/langsmith-go/commit/729289f471e210686606d41b0e9b8ec5291b3883))
* per-priority queue charts on the deployment metrics page ([247a375](https://github.com/langchain-ai/langsmith-go/commit/247a3752aee5e5c3eba8d338caa706591259b8f3))
* scope roster queue review to dealt assignments ([b9814a8](https://github.com/langchain-ai/langsmith-go/commit/b9814a88fbd140d85b9a2c8427ed24fce8004082))
* **sdk:** generate workspace secrets list ([c9c6337](https://github.com/langchain-ai/langsmith-go/commit/c9c633799b5e17255c4fc38147313da5250a15cf))
* **sdks:** move internal methods off deprecated endpoints ([360fc57](https://github.com/langchain-ai/langsmith-go/commit/360fc57be74f19f8af98462b7ec5568181ec7195))


### Bug Fixes

* **api:** return the full workspace from create and rename ([2a86fc1](https://github.com/langchain-ai/langsmith-go/commit/2a86fc17bfa40149115cc17562d7ebd0245624e0))
* **sandboxes:** never attach proxy credentials to non-canonical paths ([f7ed626](https://github.com/langchain-ai/langsmith-go/commit/f7ed626332f5b045a955789e016143ef6cbb2c83))


### Chores

* **deps:** bump the minor-and-patch group across 2 directories with 13 updates ([226fa59](https://github.com/langchain-ai/langsmith-go/commit/226fa590cb9d953b42968775e09e381ded644e0e))


### Documentation

* clarify public trace query read semantics ([752cbee](https://github.com/langchain-ai/langsmith-go/commit/752cbeebdd57070e0cb8561b750298df33892ef2))

## [0.32.0](https://github.com/langchain-ai/langsmith-go/compare/v0.31.0...v0.32.0) (2026-11-13)


### ⚠ BREAKING CHANGES

* **sessions:** publish v2 write APIs and SDK methods
* **sandboxes:** require explicit permissions for sandbox access delegation
* **sandboxes:** add literal and callback proxy attribution
* **api:** document commit manifest_sha as base64 and require manifest on create

### Features

* **cli,sdk-go:** store profile secrets in the OS keychain ([ae21a23](https://github.com/langchain-ai/langsmith-go/commit/ae21a232c4fff65aa63a58a96a7aabf0f3832950))
* expose AI search parse in the public API and SDKs ([ff649ac](https://github.com/langchain-ai/langsmith-go/commit/ff649acba41481d4295b0b3f3837a538d0298a05))
* parse AI search in query endpoints ([e02bdb4](https://github.com/langchain-ai/langsmith-go/commit/e02bdb434d2ab4ef5be334dac9cd15e120f3d4ae))
* **rules:** deprecate GET /api/v1/runs/rules and index run_rules for V2 paging ([8d4c563](https://github.com/langchain-ai/langsmith-go/commit/8d4c563387a16163f2b3dde7e697cd3d0edbc850))
* **run-rules:** accept v2 filters for thread evaluators ([2361be7](https://github.com/langchain-ai/langsmith-go/commit/2361be759676ccfa00cfe8ada00fa79f5fba0310))
* **sandboxes:** add literal and callback proxy attribution ([0743f5c](https://github.com/langchain-ai/langsmith-go/commit/0743f5c04d7270c09a10b6b1509f81f172202b0d))
* **sandboxes:** require explicit permissions for sandbox access delegation ([e2379f8](https://github.com/langchain-ai/langsmith-go/commit/e2379f8e915593292b0e4badb1f8e2529b370746))
* **sandboxes:** restrict header rules to an exact scheme and port ([e1047f2](https://github.com/langchain-ai/langsmith-go/commit/e1047f2a976f51a9245db3c6df4ad3761fac16c7))
* **sdks:** add paginated V2 rule-list methods ([f63ed2f](https://github.com/langchain-ai/langsmith-go/commit/f63ed2f72125cc071bbe512bb028c45f366183fc))
* **sdks:** let a Go sandbox command start take the caller's command ID ([18f7cc0](https://github.com/langchain-ai/langsmith-go/commit/18f7cc0919d4e566f5dd1523d8c9561dc0d7d27c))
* search agents by normalized name or ID ([0e0cb6c](https://github.com/langchain-ai/langsmith-go/commit/0e0cb6cdd2a647bc6ee4ab7e725e87d026664148))
* **sessions:** publish v2 write APIs and SDK methods ([6997ebf](https://github.com/langchain-ai/langsmith-go/commit/6997ebf044c3e8d79bdf80eb62065cad6400496b))
* show total agent count in the table header ([307d192](https://github.com/langchain-ai/langsmith-go/commit/307d1925678209bd937202644150b302be054801))


### Bug Fixes

* **api:** document commit manifest_sha as base64 and require manifest on create ([4603d9c](https://github.com/langchain-ai/langsmith-go/commit/4603d9c4f25a9f5bf27215647731127b292969dc))
* enable changing Studio no-code agent owners ([4855949](https://github.com/langchain-ai/langsmith-go/commit/4855949a0bbedba6fc74ca709659e336d52cad85))
* **hub:** return the canonical repo model from PATCH /api/v1/repos ([ed09e78](https://github.com/langchain-ai/langsmith-go/commit/ed09e780fd3d6578e41fa63c782299dfca99cce9))
* **sandboxes:** relaunch Chrome when an extension it launched with is removed ([eb63f41](https://github.com/langchain-ai/langsmith-go/commit/eb63f4127481f471678c601d656007e11f5478fe))
* **sessions:** align v1 endpoint sunset notices to July 1, 2027 ([ff428dc](https://github.com/langchain-ai/langsmith-go/commit/ff428dc9a96f9fdfb098e70e38868ffb3e209a92))

## [0.31.0](https://github.com/langchain-ai/langsmith-go/compare/v0.30.0...v0.31.0) (2026-11-06)


### ⚠ BREAKING CHANGES

* **sessions:** filter GET /api/v2/sessions by session type
* **api:** hide the Missing sentinel from annotation queue and chart PATCH schemas

### Features

* add evaluator metadata field ([b24761a](https://github.com/langchain-ai/langsmith-go/commit/b24761aeed2faea4b9b8dd7b93da7e2aaa3f2894))
* **agent-platform:** expose the agent's UUID on agent responses ([270aff0](https://github.com/langchain-ai/langsmith-go/commit/270aff02d9faad6da37b5891dcbcbb81f32a3454))
* **datasets:** deprecate PUT /datasets/{dataset_id}/splits ([dac6713](https://github.com/langchain-ai/langsmith-go/commit/dac6713e94d563ac6840dcc7e6f4d72b56d3a67d))
* **engine:** add issue type (actionable | finding) ([03e7a91](https://github.com/langchain-ai/langsmith-go/commit/03e7a919430d8f3041ae61e04feeb66f60ef9b1a))
* filter evaluators by metadata ([b89169b](https://github.com/langchain-ai/langsmith-go/commit/b89169b2bbf2edba9393ef0cc8349180afa08252))
* generate SQL query SDK clients ([f70902c](https://github.com/langchain-ai/langsmith-go/commit/f70902c7da8e7db07e63e84ed23a556a710b7bf8))
* llm-gateway: add option to exclude content in traces to langsmith-go ([123299d](https://github.com/langchain-ai/langsmith-go/commit/123299d4127f3479cc827f5cca0c8f4c78e9f493))
* **run-rules:** thread-level decision-model rules ([b1f94f3](https://github.com/langchain-ai/langsmith-go/commit/b1f94f3c2a316fc4fad735e26a64d5ada9c847d3))
* **sdk:** add datasets.listV2 for GET /api/v2/datasets ([5a7df1d](https://github.com/langchain-ai/langsmith-go/commit/5a7df1df33545fb8c8454610483fc83c1d5dc315))
* **sessions:** accept longlived_ttl_days on POST and PATCH /sessions ([b8581ea](https://github.com/langchain-ai/langsmith-go/commit/b8581ea87050b58729bcc0d993fd3e9aeb1eb6cf))
* **sessions:** add cursor-paginated GET /api/v2/sessions ([175de58](https://github.com/langchain-ai/langsmith-go/commit/175de5837628c2f75430c367c8996b0e918742cb))
* **sessions:** filter GET /api/v2/sessions by session type ([2a39935](https://github.com/langchain-ai/langsmith-go/commit/2a3993528b8d3767f264d25c86071169dc6a3699))
* **ttl:** make the allowed long-lived retention days configurable ([b3525e7](https://github.com/langchain-ai/langsmith-go/commit/b3525e7c4cb6872cb3f18596cda8aca8ff74b0d6))


### Bug Fixes

* **api:** hide the Missing sentinel from annotation queue and chart PATCH schemas ([be9bb9a](https://github.com/langchain-ai/langsmith-go/commit/be9bb9afbd3b5aedcb14cee6d9c580224b986664))
* **api:** return the canonical workspace model from GET /api/v1/settings ([14923b6](https://github.com/langchain-ai/langsmith-go/commit/14923b6d791a049e922f613179e8161356b3e83c))


### Documentation

* **annotation-queues:** document extend_trace_retention default on add items ([c43b66a](https://github.com/langchain-ai/langsmith-go/commit/c43b66a897bbb5df3af8415a4b8693e774e9f707))

## [0.30.0](https://github.com/langchain-ai/langsmith-go/compare/v0.29.3...v0.30.0) (2026-11-05)


### ⚠ BREAKING CHANGES

* **sessions:** document project costs as numbers

### Features

* **cli:** add langsmith evaluators create-decision-model ([838a341](https://github.com/langchain-ai/langsmith-go/commit/838a341dd8285c876979cfe29041138c73c53c43))
* **commits:** add cursor pagination to commits list ([4518976](https://github.com/langchain-ai/langsmith-go/commit/451897639cc2d3729e0672aa031d1e1dbb2ff763))
* **sandboxes:** apply the sandbox delete-after-stop default to browsers ([108afb0](https://github.com/langchain-ai/langsmith-go/commit/108afb07bd4a2b4c97fa2cb3bd4f9ecc39dcbbe7))
* **sandboxes:** AWS session tags on proxy role rules ([ee6099c](https://github.com/langchain-ai/langsmith-go/commit/ee6099c3cdd6db9837b699a524c369cd344c1988))
* **sandboxes:** narrow AWS/GCP proxy rules with match_hosts, pass through presigned URLs ([56f0a23](https://github.com/langchain-ai/langsmith-go/commit/56f0a23288734367f2234238bbced8014da44490))
* **sdk:** add bulk example metadata update to the SDKs ([703aa06](https://github.com/langchain-ai/langsmith-go/commit/703aa068e3390a830f31ff4efc48e39fe0942478))


### Bug Fixes

* **evaluators:** show the effective spend limit in the evaluator tables ([2a50269](https://github.com/langchain-ai/langsmith-go/commit/2a5026981eb6a2d354f6aaf9780f26a6c93e1673))
* expose session dashboards in Python and TypeScript SDKs ([c5f892d](https://github.com/langchain-ai/langsmith-go/commit/c5f892dae2c0ad67c2e3a8c0707a3ad8d5e6c320))
* **sdks:** accept 204 No Content from delete endpoints ([203ebde](https://github.com/langchain-ai/langsmith-go/commit/203ebdee0c5a63687a9155473bdef20d4e896bd4))
* **sdks:** unify shared-profile OAuth refresh locking ([f1d2221](https://github.com/langchain-ai/langsmith-go/commit/f1d222123c9719ec991117eaac4a4725de757748))
* **sessions:** document project costs as numbers ([0feab84](https://github.com/langchain-ai/langsmith-go/commit/0feab84c15affe1a29637a720b11009d25fa6a81))
* **traceopenai:** record gen_ai.response.model ([da92f25](https://github.com/langchain-ai/langsmith-go/commit/da92f257bdad6082f0e9c8c873cb5275b203198e))


### Documentation

* **sandboxes:** document match_paths on proxy rules ([a5c8f3d](https://github.com/langchain-ai/langsmith-go/commit/a5c8f3d0ccd90f7cdc6b1419736e247c4a514b0a))

## [0.29.3](https://github.com/langchain-ai/langsmith-go/compare/v0.29.2...v0.29.3) (2026-10-29)


### Features

* add HTTPS destination rewrite rules for sandboxes ([14d671e](https://github.com/langchain-ai/langsmith-go/commit/14d671e24af6efaf7d79f057b5c3b5c84ee51797))
* **annotation-queues:** rubric item required_if and visible_if conditions ([a28bdcc](https://github.com/langchain-ai/langsmith-go/commit/a28bdcc150de00ad59d77f60e1750c09f4cbe9da))
* **cli:** let profiles read the API key from an env var or command ([ee5e9cc](https://github.com/langchain-ai/langsmith-go/commit/ee5e9cc799dc5a277f96db86e909148ea86ef843))
* **feedback:** add allows_multiple_categories flag to categorical feedback configs ([7cc416b](https://github.com/langchain-ai/langsmith-go/commit/7cc416ba57b8aefdac4aad4c7a278d4dc3672e83))
* **sandboxes:** allow non-persistent mode for all tenants ([e70d986](https://github.com/langchain-ai/langsmith-go/commit/e70d986f1f5123395c1f97928cebf126152ad3b6))
* **sandboxes:** show granular usage instead of dollar estimates ([4409c0f](https://github.com/langchain-ai/langsmith-go/commit/4409c0fe339cf96de24c9847cd7f48969a051ef4))
* **sdks:** add create_decision_model to the generated SDKs ([2578444](https://github.com/langchain-ai/langsmith-go/commit/257844455b8a086962c83cc3569d7a402ff8512f))
* show dataplane name in workspace selector ([2753c72](https://github.com/langchain-ai/langsmith-go/commit/2753c721226f46ca11bd5d829cc3383b570d4eb3))
* trace AI search planning and configure model reasoning ([90c8f04](https://github.com/langchain-ai/langsmith-go/commit/90c8f04abff6183bea74c7ebcb52237a8d744c97))


### Bug Fixes

* **sandboxes:** cap non-persistent sandbox disk at 16 GiB per vCPU ([4a0fa23](https://github.com/langchain-ai/langsmith-go/commit/4a0fa23d3c941779a1bf6ac77a7e5c76b9c02fda))
* **sandboxes:** retain recorded storage across sampling gaps ([a38ad87](https://github.com/langchain-ai/langsmith-go/commit/a38ad8716a564b2c37b77b2101549327fed9fcaa))


### Documentation

* **api:** describe the annotation queue, example and feedback token CLI flags ([b6af391](https://github.com/langchain-ai/langsmith-go/commit/b6af39147357ce5e6610ca10d79e3ca614869349))

## [0.29.2](https://github.com/langchain-ai/langsmith-go/compare/v0.29.1...v0.29.2) (2026-10-27)


### Features

* **backend:** add support for uploading custom avatars for agents ([9ea904c](https://github.com/langchain-ai/langsmith-go/commit/9ea904cbe1919dbc724d130d41140449eb777c4c))
* **cli:** expose workspaces retrieve, update and delete to the CLI ([6544ad1](https://github.com/langchain-ai/langsmith-go/commit/6544ad16fd5af903d561035dc6c555f61e14383c))
* include subtree usage in frontend runs queries ([fd899a7](https://github.com/langchain-ai/langsmith-go/commit/fd899a771582148cfa9c30c7ffacd90de672375a))
* **sdks:** stream v2 run, trace and thread queries ([fb9cdcc](https://github.com/langchain-ai/langsmith-go/commit/fb9cdccc51778c8ab9b1da8b965d81f09c5c1f26))


### Bug Fixes

* align v1 session write responses (LSO-4121, LSO-4130) ([00834a1](https://github.com/langchain-ai/langsmith-go/commit/00834a10122aaa8ef2e2bad349827f6f22101eca))

## [0.29.1](https://github.com/langchain-ai/langsmith-go/compare/v0.29.0...v0.29.1) (2026-10-26)


### Features

* **engine:** scope GitHub fixes to the instance they were opened on ([33c50ce](https://github.com/langchain-ai/langsmith-go/commit/33c50ce36b7f418b676689e5d6f6126ecf6b0464))
* **sandboxes:** accept proxy_config when creating a browser ([354f3cc](https://github.com/langchain-ai/langsmith-go/commit/354f3ccfe2b03687038b4fb11e6c8c9a47f204f9))
* **sandboxes:** embed token-mode service URLs and browser windows with the token kept out of server-visible URLs ([aa0ece5](https://github.com/langchain-ai/langsmith-go/commit/aa0ece56b20e6e4f2f837db2d79ec7742c859f8f))


### Bug Fixes

* **sdk-go:** make concurrent OAuth refreshes reliable on Windows ([844e61a](https://github.com/langchain-ai/langsmith-go/commit/844e61aa14ec716849dd01f66be1c55b3eb72768))


### Documentation

* remove the beta label from agent addressing ([08c3e46](https://github.com/langchain-ai/langsmith-go/commit/08c3e4679513cb1d5296a4e202b254e23b29b74b))
* **threads:** bring POST /api/v2/threads/query into API standards compliance ([7422692](https://github.com/langchain-ai/langsmith-go/commit/74226921fc25ed8b43132271fedb8e663d5f3a23))

## [0.29.0](https://github.com/langchain-ai/langsmith-go/compare/v0.28.3...v0.29.0) (2026-10-24)


### ⚠ BREAKING CHANGES

* **sandboxes:** add sandbox volumes

### Features

* add agent owner API support ([f6c09cf](https://github.com/langchain-ai/langsmith-go/commit/f6c09cffc168a2c972ee894034bab48a655e36d5))
* **agents:** add agent registry CRUD to SDKs and CLI ([6287c71](https://github.com/langchain-ai/langsmith-go/commit/6287c71722ab27ee5261b6188668a9d09b00cd6c))
* allow listing examples without default fields ([774cb57](https://github.com/langchain-ai/langsmith-go/commit/774cb575e47998fad3074e210115018ced642fa0))
* **cli:** expose datasets clone to the CLI ([b616257](https://github.com/langchain-ai/langsmith-go/commit/b616257491cca2000a6eb39590987a01c4be349f))
* **cli:** expose datasets share to the CLI ([63869bc](https://github.com/langchain-ai/langsmith-go/commit/63869bc8294b18095c518328f3460dadd296a786))
* **cli:** expose datasets splits to the CLI ([7f8c098](https://github.com/langchain-ai/langsmith-go/commit/7f8c0981837caa54168cb53528f524bec6bd2f0f))
* **cli:** expose datasets update to the CLI ([397f394](https://github.com/langchain-ai/langsmith-go/commit/397f394286a68c352d8356950f95f4ce676cec70))
* **cli:** expose datasets update-tags to the CLI ([fb89d53](https://github.com/langchain-ai/langsmith-go/commit/fb89d536961940d2ddd691ca4d826aa687f751a4))
* **cli:** expose runs share and get-url to the CLI ([5dd01c5](https://github.com/langchain-ai/langsmith-go/commit/5dd01c5d6f9556c4b300b9047e540c10ba01a24a))
* **engine:** scan and fix GitLab projects through a workspace service account ([9ffa090](https://github.com/langchain-ai/langsmith-go/commit/9ffa0904ddc4c0483124fc21ae497193b495b12f))
* **evaluators:** save decision-model evaluators with the decision_model type ([f82d8eb](https://github.com/langchain-ai/langsmith-go/commit/f82d8eb28e2e00ce3b2c226a9b2e5f135a222811))
* **sandboxes:** add sandbox volumes ([9f003fe](https://github.com/langchain-ai/langsmith-go/commit/9f003fea0ae18d58346b9a0b76029118f447da13))
* **sandboxes:** browser window links start a stopped browser ([cc87a98](https://github.com/langchain-ai/langsmith-go/commit/cc87a98c1f12819102e954212f5c154b86eb0922))
* **sandboxes:** create non-persistent sandboxes with `persistent: false` (private beta), never billed for storage ([dd8fc3b](https://github.com/langchain-ai/langsmith-go/commit/dd8fc3b457692e2ecfe983ee345e2d2d12a042c4))
* **sandboxes:** let LangSmith login service URLs be embedded by named origins ([329495c](https://github.com/langchain-ai/langsmith-go/commit/329495c3cf01ef809ea2af0b32fb96844ff040bd))
* **sandboxes:** relay sandbox egress through a customer's network ([c38769f](https://github.com/langchain-ai/langsmith-go/commit/c38769f583530df0c6b1942f4bff7e7e5d93a6bb))
* **sandboxes:** sandbox functions ([913dcb2](https://github.com/langchain-ai/langsmith-go/commit/913dcb27cd97ed0f4d32dc8977fa6e546482c780))


### Bug Fixes

* **gateway:** trace Bedrock Runtime Anthropic calls ([deaa0ce](https://github.com/langchain-ai/langsmith-go/commit/deaa0ce9ea865b25b46e5b77b3d0ed4c62a80704))
* **sandboxes:** add cursor pagination to registry listing ([f54de3f](https://github.com/langchain-ai/langsmith-go/commit/f54de3f60478e45c889a26920c408fe361dbd3c7))
* **sdk:** default Go agent creation to EXTERNAL ([b50a4ae](https://github.com/langchain-ai/langsmith-go/commit/b50a4ae3a6c02d86a5c6705c077cf648c3d1ebb8))
* update reference outputs ([987fd26](https://github.com/langchain-ai/langsmith-go/commit/987fd26384c89906b551ec1c8fc25671e6403c06))


### Refactors

* **connections:** move the connector into the Go SDK ([68d6619](https://github.com/langchain-ai/langsmith-go/commit/68d66197fd3ff76fa49c2a74468d89fe536304d6))

## [0.28.3](https://github.com/langchain-ai/langsmith-go/compare/v0.28.2...v0.28.3) (2026-10-20)


### Features

* **evaluators:** add a decision evaluator type ([34a3f25](https://github.com/langchain-ai/langsmith-go/commit/34a3f254693e0a3276aacb724005f266d244732b))
* **runs:** add feedback modified_at window to /v2/traces/query ([23bde37](https://github.com/langchain-ai/langsmith-go/commit/23bde371ee7b46f2197a66c737eb8ddf71276ac8))
* **sandboxes:** add argv exec and the browser beta to the Go SDK ([efa785f](https://github.com/langchain-ai/langsmith-go/commit/efa785f198a47991a755a3e594029c3812382025))
* **sandboxes:** browser window controller, view/act links and window size ([b7afe16](https://github.com/langchain-ai/langsmith-go/commit/b7afe16318e65fd31753fb618d7ed807c980e78c))
* **sandboxes:** carry sandbox settings into snapshots with include ([e089f91](https://github.com/langchain-ai/langsmith-go/commit/e089f9189aae8447cdbbf9ae36506e5463802123))
* **sandboxes:** embeddable browser window links with control signals ([a67680f](https://github.com/langchain-ai/langsmith-go/commit/a67680f490129aa5c4ee73d04f3270e59bfb91ee))
* **sandboxes:** let browser sandboxes share an attached sandbox's localhost ([6b5c0fd](https://github.com/langchain-ai/langsmith-go/commit/6b5c0fdf533a8862f1071b48a1f9233e07d0bc1d))


### Bug Fixes

* **sdks:** serialize Go addresses as plain data ([609d169](https://github.com/langchain-ai/langsmith-go/commit/609d1696b95f4b8db27c6fd2b88ac2e09ef757f9))
* support Standard Units in sandbox cost breakdowns ([bee5e4c](https://github.com/langchain-ai/langsmith-go/commit/bee5e4c5a0e6de975ef80228b343404b37445319))


### Chores

* **sdks:** stop committing generated .stats.yml ([37ed706](https://github.com/langchain-ai/langsmith-go/commit/37ed706325ead9367c557712f23590b2ffa652f5))


### Build System

* **sdks:** share sandbox mount and proxy config models ([f2230fa](https://github.com/langchain-ai/langsmith-go/commit/f2230fabc36de8abd2d233fdf6833b45606193ed))

## [0.28.2](https://github.com/langchain-ai/langsmith-go/compare/v0.28.1...v0.28.2) (2026-10-16)


### Features

* **code-eval-v2:** allow trajectory on code_evaluator_input storage ([8472e48](https://github.com/langchain-ai/langsmith-go/commit/8472e4850b5b0158a47fe32b9610566e906312d8))
* **code-evals:** require advanced_features for code_evaluator_input ([7c95ffa](https://github.com/langchain-ai/langsmith-go/commit/7c95ffad423d4c63ddc0dcd60e1ff0df9de95e5f))
* **evaluators:** scope evaluator spend and run rules to an agent ([60b6f1b](https://github.com/langchain-ai/langsmith-go/commit/60b6f1b495c14ba130a5a3e465f682817d14b94f))
* **evaluators:** workspace_secrets_keys on code evaluator CRUD ([9575188](https://github.com/langchain-ai/langsmith-go/commit/9575188298d8c6f1022ca7100646ba5e3e9df91f))
* **feedback-configs:** deleting an enforced config turns it off ([1f4ab04](https://github.com/langchain-ai/langsmith-go/commit/1f4ab0462f40dc3b8b7279f83d3281b7960c0d1b))
* **sdk:** expose prompt webhooks in the SDKs and the langsmith CLI ([0dbea70](https://github.com/langchain-ai/langsmith-go/commit/0dbea708005fe2411b3e16c82de549333020eb34))
* **sdks:** send OTLP traces to an Agent environment from the Go tracer ([e181277](https://github.com/langchain-ai/langsmith-go/commit/e1812777f454ba884f1a2d6d10cfb5698e51ef4a))


### Bug Fixes

* **sdks:** regenerate sdks/go for the GCP proxy rule variants ([6a2ff57](https://github.com/langchain-ai/langsmith-go/commit/6a2ff575fa559ef19baf3111b59793f62f6bdfe7))


### Performance Improvements

* load sandbox cost pages and totals independently ([54551aa](https://github.com/langchain-ai/langsmith-go/commit/54551aa0fea8f5456d5cb25356e86acbbdd9cfc5))

## [0.28.1](https://github.com/langchain-ai/langsmith-go/compare/v0.28.0...v0.28.1) (2026-10-14)


### Features

* **feedback:** add feedback_config_id field to feedback creation ([e7d3176](https://github.com/langchain-ai/langsmith-go/commit/e7d317638e3638c80ca36bd6dfc041b0529e2d82))
* **runs:** add ai_search field and SSE streaming to query endpoints ([e7d3176](https://github.com/langchain-ai/langsmith-go/commit/e7d317638e3638c80ca36bd6dfc041b0529e2d82))
* **runs:** add min/max feedback_modified_at filter fields ([e7d3176](https://github.com/langchain-ai/langsmith-go/commit/e7d317638e3638c80ca36bd6dfc041b0529e2d82))
* **sandbox:** accept any JOSE asymmetric algorithm chosen by the JWKS key ([e7d3176](https://github.com/langchain-ai/langsmith-go/commit/e7d317638e3638c80ca36bd6dfc041b0529e2d82))
* **sandboxes:** add Azure Blob mount and Azure proxy auth config support ([e7d3176](https://github.com/langchain-ai/langsmith-go/commit/e7d317638e3638c80ca36bd6dfc041b0529e2d82))
* **sandboxes:** add encryption spec and cache/encryption mount variants ([e7d3176](https://github.com/langchain-ai/langsmith-go/commit/e7d317638e3638c80ca36bd6dfc041b0529e2d82))
* **sandboxes:** add subject_scope and workload identity fields to AWS and GCP configs ([e7d3176](https://github.com/langchain-ai/langsmith-go/commit/e7d317638e3638c80ca36bd6dfc041b0529e2d82))


### Chores

* stop pinning a version in the README install section ([e7d3176](https://github.com/langchain-ai/langsmith-go/commit/e7d317638e3638c80ca36bd6dfc041b0529e2d82))

## [0.28.0](https://github.com/langchain-ai/langsmith-go/compare/v0.27.1...v0.28.0) (2026-10-09)


### ⚠ BREAKING CHANGES

* **issues:** add required message field to bot mention, remove fix_handoff_bot_user_id
* **feedback:** replace agent_id/agent_environment fields with address string

### Features

* add agent, experiment and evaluator addresses ([#117](https://github.com/langchain-ai/langsmith-go/issues/117)) ([591b3e8](https://github.com/langchain-ai/langsmith-go/commit/591b3e89a4e91bb644a65a160051ca425d892e6a))
* add can_use_teams field to instance info response ([c024373](https://github.com/langchain-ai/langsmith-go/commit/c0243733393b5a6dd4b783e94450539f01290f8a))
* add code_evaluator_input field to code evaluator config ([c018d4d](https://github.com/langchain-ai/langsmith-go/commit/c018d4dae82f5899e9b0f08cb4910500053fe052))
* **annotation-queues:** add feedback_config field to queue schema ([265a4bc](https://github.com/langchain-ai/langsmith-go/commit/265a4bc4a2598bcad7878c1c1b0108d3eb3f097f))
* **evaluators:** add code_evaluator_input to code evaluator schemas ([5c02a14](https://github.com/langchain-ai/langsmith-go/commit/5c02a14518a688ec51b6cc45c5e16cced529d3a6))
* **feedback:** add feedback_config_id field and expose id on feedback config ([77be09d](https://github.com/langchain-ai/langsmith-go/commit/77be09dc745bd9b0627df11e54d283df7fe363e2))
* **feedback:** replace agent_id/agent_environment fields with address string ([7c1a0d9](https://github.com/langchain-ai/langsmith-go/commit/7c1a0d9f8861a26ed69b938e939d324bce31dc5c))
* **issues:** add required message field to bot mention, remove fix_handoff_bot_user_id ([25a977b](https://github.com/langchain-ai/langsmith-go/commit/25a977b58b499a80114e987ef46ea3d8735821e8))
* **runs:** add prompt and completion cost detail metric fields ([5307182](https://github.com/langchain-ai/langsmith-go/commit/53071824e26d6d58e5aaaec8c690a70050946427))
* **runs:** add prompt and completion token detail metric fields ([b12108a](https://github.com/langchain-ai/langsmith-go/commit/b12108a4142ba4e42a61e74755a4a41bc943059e))
* **sessions:** add resolve endpoint to look up a tracing project by address ([d4e4bde](https://github.com/langchain-ai/langsmith-go/commit/d4e4bded083b5e53ef64ade213ba7ee688336c58))
* **tracing:** always attach revision_id from LANGSMITH_REVISION_ID ([#116](https://github.com/langchain-ai/langsmith-go/issues/116)) ([73c80b2](https://github.com/langchain-ai/langsmith-go/commit/73c80b22b811def0b38c6c4e0ee4ade6fd2cac12))
* **webhooks:** add test_webhook_destination endpoint ([2b4c60c](https://github.com/langchain-ai/langsmith-go/commit/2b4c60cb5d23e1e74cdb83c9291ed0a8be3d26b1))

## [0.27.1](https://github.com/langchain-ai/langsmith-go/compare/v0.27.0...v0.27.1) (2026-10-02)


### Features

* add AgentAddress type and address field to runs and feedback ([83ed9d3](https://github.com/langchain-ai/langsmith-go/commit/83ed9d3bc2d7acc8421508148a5e007a3c12e267))
* add match_headers field to header injection rules ([c28f747](https://github.com/langchain-ai/langsmith-go/commit/c28f747bbf89b03f9c411546c245ef6bac4a1184))
* add slack_handoff and fix_handoff_bot_user_id fields to webhook responses ([b1b05c8](https://github.com/langchain-ai/langsmith-go/commit/b1b05c833ec5f2b4c7c6c50385a73796448d0a22))
* attach sandbox IDs to active trace metadata ([#113](https://github.com/langchain-ai/langsmith-go/issues/113)) ([94658b5](https://github.com/langchain-ai/langsmith-go/commit/94658b5a853e403909f31d6958356bf2b2178fba))
* **datasets:** add delete example endpoint ([538e8a1](https://github.com/langchain-ai/langsmith-go/commit/538e8a182e75995b27d4af16b8517c4fcbbc5abf))
* **info:** add engine_github_web_base_url field to info response ([27a5b72](https://github.com/langchain-ai/langsmith-go/commit/27a5b720a02d76d58ac8fbe61c195e3cab91e752))

## [0.27.0](https://github.com/langchain-ai/langsmith-go/compare/v0.26.7...v0.27.0) (2026-09-29)


### ⚠ BREAKING CHANGES

* **projects:** delete returns 202 with Location header instead of 200

### Features

* **deployments:** add baseline/preview experiment and dataset id fields ([409c8ce](https://github.com/langchain-ai/langsmith-go/commit/409c8ce140d2f6a82c914d164cb0ad4d87315062))
* **ingestion:** accept Agent addressing on single and batch runs ([f37e62a](https://github.com/langchain-ai/langsmith-go/commit/f37e62a68ed6896f60dd18640b1903e973b7c020))
* **issues:** add evidence and runs-analytics metric schemas to Issue model ([5c81d52](https://github.com/langchain-ai/langsmith-go/commit/5c81d520e5a4eefb2359db9644a341ebed5ba98c))
* **issues:** add fixes array to Issue response with new Fix schema ([d48981f](https://github.com/langchain-ai/langsmith-go/commit/d48981f138a59e344409b2933cf25efb2509573f))
* **projects:** add optional extra field to project schema ([1f0f626](https://github.com/langchain-ai/langsmith-go/commit/1f0f626c5103b53a9b3bab621ba6479b729ba0af))
* **runs:** add tag_value_id filter query parameter ([1f6004f](https://github.com/langchain-ai/langsmith-go/commit/1f6004f6a9234f22ded1ff30212465858ce71115))
* **sandboxes:** add csp_sandbox field and new enum values for download-url ([efeea06](https://github.com/langchain-ai/langsmith-go/commit/efeea06f60aa9990a51a197eac24afb863248282))
* **sandbox:** verify service URL user tokens and proxy callbacks ([#109](https://github.com/langchain-ai/langsmith-go/issues/109)) ([be22f4c](https://github.com/langchain-ai/langsmith-go/commit/be22f4c2b778fcb3fd7c3d4fc0dffdf7d3bbef19))


### Bug Fixes

* **auth:** make profile OAuth refresh safe to rely on exclusively ([#110](https://github.com/langchain-ai/langsmith-go/issues/110)) ([74df1f1](https://github.com/langchain-ai/langsmith-go/commit/74df1f1323a58fd331b492016739c4140ae54bdf))
* build, lint, and test failures (fix(projects)!: delete returns 202 with Location header instead of 200) ([2a34ace](https://github.com/langchain-ai/langsmith-go/commit/2a34ace229673496b36d2e65a2be3869a90c4fcd))
* **evaluators:** type managed_code_evaluator_key as an enum ([92e4801](https://github.com/langchain-ai/langsmith-go/commit/92e4801aaef6d386998726b9c5080b0655541fda))
* **projects:** delete returns 202 with Location header instead of 200 ([d03fa1e](https://github.com/langchain-ai/langsmith-go/commit/d03fa1ee95903fc94896aa9c6ef027c1ed14d237))
* **runs:** deprecate error field in favour of extra.error ([a0acfdb](https://github.com/langchain-ai/langsmith-go/commit/a0acfdb5f3b0921bb1d9170971d4b5c7d700885b))
* **sandbox:** require an audience when verifying proxy callbacks ([#111](https://github.com/langchain-ai/langsmith-go/issues/111)) ([5d0b4e5](https://github.com/langchain-ai/langsmith-go/commit/5d0b4e57c32b63aaee58111daa530779933df828))


### Reverts

* **stlc:** isolate SDK builds from publishing credentials ([#43780](https://github.com/langchain-ai/langsmith-go/issues/43780)) ([f9f468b](https://github.com/langchain-ai/langsmith-go/commit/f9f468bc499ae5aae59348b6744e36d4bb068ba8))


### Chores

* **annotation-queues:** note delete items removes active and completed ([c9e993e](https://github.com/langchain-ai/langsmith-go/commit/c9e993e334777de77142cf9a1b0895eb00fcf293))
* **sandboxes:** update access field description for restricted mode ([8c0f552](https://github.com/langchain-ai/langsmith-go/commit/8c0f552d716f7391c151cda1fcb33eee0c69c92e))

## [0.26.7](https://github.com/langchain-ai/langsmith-go/compare/v0.26.6...v0.26.7) (2026-09-22)


### Features

* add require_attachments optional boolean field to request ([bf9dbff](https://github.com/langchain-ai/langsmith-go/commit/bf9dbff76ec957bbedd9cab8ff9b78fa785d74d8))
* **charts:** add preview method endpoint ([9106def](https://github.com/langchain-ai/langsmith-go/commit/9106defb63ba52e2a481d9bcdaefc1e58cd5f048))
* **evaluators:** add managed code evaluator key and settings fields ([da3b47c](https://github.com/langchain-ai/langsmith-go/commit/da3b47c867c2a486dd51e72bc31eb2a008bb38e3))
* **evaluators:** add require_attachments field to evaluator schemas ([cee82d0](https://github.com/langchain-ai/langsmith-go/commit/cee82d040bab3ffb7810ff2e7892cecba5d56de3))
* **sandboxes:** add delegated_from_sandbox_id field to audit log context ([c5d7a19](https://github.com/langchain-ai/langsmith-go/commit/c5d7a19f5bbff7958c3fb07d1c4b1cde3c0c55a3))
* **sandboxes:** add list and delete service URL sharing endpoints ([2e486ef](https://github.com/langchain-ai/langsmith-go/commit/2e486ef7ae69e3d7b8d4136456d2673c1bc5f633))

## [0.26.6](https://github.com/langchain-ai/langsmith-go/compare/v0.26.5...v0.26.6) (2026-09-18)


### Features

* add granularity query parameter to usage metrics endpoint ([d2d4236](https://github.com/langchain-ai/langsmith-go/commit/d2d42363e214bbd4be9354c52204ca4536f6ccc0))
* **evaluators:** add agent_id filter parameter to list endpoint ([8c18031](https://github.com/langchain-ai/langsmith-go/commit/8c180310777dd8210e183de8a5ed2e3e3bd0a3f3))
* **insights:** add list, update, and delete methods for job configs ([372d153](https://github.com/langchain-ai/langsmith-go/commit/372d1532c692270c0fa34213f89545e772bd58e0))
* **runs:** add trace_filter and tree_filter query parameters ([08d9992](https://github.com/langchain-ai/langsmith-go/commit/08d9992219cf7af53320b6b38746e72ef438bb07))
* **sandboxes:** add access_delegation field to sandbox create and response ([6184a75](https://github.com/langchain-ai/langsmith-go/commit/6184a75e05e52869a351bdc75cf8866dda6acdd0))
* **threads:** add turn_number field and TURN_NUMBER select option to thread traces ([17aad6a](https://github.com/langchain-ai/langsmith-go/commit/17aad6a447f4a77b7fc76e43ddc822537bd98f18))


### Chores

* **sandboxes:** update snapshot endpoint descriptions ([8421f76](https://github.com/langchain-ai/langsmith-go/commit/8421f7641dbcfd59835f4b2043cd9db40201be2f))


### Build System

* **deps:** bump go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp ([68d82d8](https://github.com/langchain-ai/langsmith-go/commit/68d82d8e385ce87d121d88334e964f480f157900))
* **deps:** bump go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp from 1.44.0 to 1.45.0 in the go_modules group across 1 directory ([#223](https://github.com/langchain-ai/langsmith-go/issues/223)) ([d2859c9](https://github.com/langchain-ai/langsmith-go/commit/d2859c92f1863174843b9c5419e340f0e7360d9d))
* **deps:** bump go.opentelemetry.io/otel/sdk from 1.44.0 to 1.46.0 in the go_modules group across 1 directory ([#105](https://github.com/langchain-ai/langsmith-go/issues/105)) ([a991745](https://github.com/langchain-ai/langsmith-go/commit/a991745b2dadba7f7aabf224375314c0f59c8d44))

## [0.26.5](https://github.com/langchain-ai/langsmith-go/compare/v0.26.4...v0.26.5) (2026-09-16)


### Features

* **insights:** document config creation ([3541f0a](https://github.com/langchain-ai/langsmith-go/commit/3541f0a730b97f55ce761b9ca46819ef5e8a81f2))
* **insights:** expose insights config creation ([#219](https://github.com/langchain-ai/langsmith-go/issues/219)) ([3dad3cf](https://github.com/langchain-ai/langsmith-go/commit/3dad3cfa6667f14c5eab5fe975d7e623378e434e))


### Documentation

* **insights:** add runnable creation example ([6e80a42](https://github.com/langchain-ai/langsmith-go/commit/6e80a42cbc9b5324521b4721c649d1d134b2d793))
* place insights example after setup ([18b27da](https://github.com/langchain-ai/langsmith-go/commit/18b27da0b8a592ec7b28e22b8c6b7bcebf998aa4))

## [0.26.4](https://github.com/langchain-ai/langsmith-go/compare/v0.26.3...v0.26.4) (2026-09-16)


### Bug Fixes

* sse: parse in chunks ([#215](https://github.com/langchain-ai/langsmith-go/issues/215)) ([2abea41](https://github.com/langchain-ai/langsmith-go/commit/2abea41e0fb128e3b9ff56710bd04717bc353105))


### Chores

* remove one `ReadAll()` for memory savings ([#214](https://github.com/langchain-ai/langsmith-go/issues/214)) ([bbf384e](https://github.com/langchain-ai/langsmith-go/commit/bbf384ef30e1229747f419f88a62f5b4d445f9cb))


### Refactors

* unify SSE parsing and simplify stream callbacks ([fe35369](https://github.com/langchain-ai/langsmith-go/commit/fe353695b708fb5eca9f5acb79e5f3fb4a43dbc7))

## [0.26.3](https://github.com/langchain-ai/langsmith-go/compare/v0.26.2...v0.26.3) (2026-09-09)


### Bug Fixes

* **traceopenai:** error the span when a Responses call fails ([#207](https://github.com/langchain-ai/langsmith-go/issues/207)) ([9a8f0fb](https://github.com/langchain-ai/langsmith-go/commit/9a8f0fb4ca7ea5effd706502980f6700bbbd037f))

## [0.26.2](https://github.com/langchain-ai/langsmith-go/compare/v0.26.1...v0.26.2) (2026-09-09)


### Bug Fixes

* bump golang.org/x/crypto to v0.56.0 ([2c5c3cd](https://github.com/langchain-ai/langsmith-go/commit/2c5c3cdc67b9bd5288f93f41b96b71d1b945ea52))
* bump golang.org/x/crypto to v0.56.0 ([#210](https://github.com/langchain-ai/langsmith-go/issues/210)) ([715c693](https://github.com/langchain-ai/langsmith-go/commit/715c6939bb7d3998aebe4e8aec3aca5f2e62ae04))


### Build System

* **deps:** bump google.golang.org/grpc ([a046caf](https://github.com/langchain-ai/langsmith-go/commit/a046cafdba409ab2820acb480e8e6dd99a999e54))
* **deps:** bump google.golang.org/grpc from 1.83.1 to 1.83.2 in the go_modules group across 1 directory ([#208](https://github.com/langchain-ai/langsmith-go/issues/208)) ([ce11118](https://github.com/langchain-ai/langsmith-go/commit/ce11118553a2aa65968d7cd1b0639178d3ca3cfc))

## [0.26.1](https://github.com/langchain-ai/langsmith-go/compare/v0.26.0...v0.26.1) (2026-09-02)


### Build System

* **deps:** bump google.golang.org/grpc ([681d9f3](https://github.com/langchain-ai/langsmith-go/commit/681d9f3cef9205438652d2ca623a99893206834b))
* **deps:** bump google.golang.org/grpc from 1.82.1 to 1.83.1 in the go_modules group across 1 directory ([#204](https://github.com/langchain-ai/langsmith-go/issues/204)) ([b0149ab](https://github.com/langchain-ai/langsmith-go/commit/b0149abe62518136f00242c6678e2d77be74ba25))

## [0.26.0](https://github.com/langchain-ai/langsmith-go/compare/v0.25.6...v0.26.0) (2026-08-24)


### ⚠ BREAKING CHANGES

* **sessions:** add trajectory_evaluators field and make it non-nullable

### Features

* **feedback:** add optional regex_validator field to feedback schema ([aea7623](https://github.com/langchain-ai/langsmith-go/commit/aea762349def45263aacc82e9259ffd78bc0ab9e))
* **issues:** add Linear integration fields to issue board responses ([14a6323](https://github.com/langchain-ai/langsmith-go/commit/14a6323b00e9a4d2553d83e67440bedc4751c7eb))
* **sandboxes:** add cursor pagination and sort_order to sandbox list ([9311c11](https://github.com/langchain-ai/langsmith-go/commit/9311c11ca6a062c4e591816f72a7c219995920c6))
* **sandboxes:** add cursor pagination and sort_order to snapshot list ([d4b44ca](https://github.com/langchain-ai/langsmith-go/commit/d4b44ca0a173ae6d6fa00440b9dbb79851aa5749))
* **sandboxes:** add description field to snapshots and proxy config ([4fe498a](https://github.com/langchain-ai/langsmith-go/commit/4fe498ad5008ddb888d70de31b3c71acb2eb0941))
* **sessions:** add trajectory_evaluators field and make it non-nullable ([e7ca103](https://github.com/langchain-ai/langsmith-go/commit/e7ca1035492245e2ee0caac75458bc94436c97af))


### Bug Fixes

* build, lint, and test failures (feat(sandboxes): add cursor pagination and sort_order to sandbox list) ([8607785](https://github.com/langchain-ai/langsmith-go/commit/8607785c6ca9e3bc75f43486b2a66f2b79058045))


### Chores

* regenerate from spec description updates ([140dc73](https://github.com/langchain-ai/langsmith-go/commit/140dc737d164510c91b24b90a329d9ab1ab9c742))
* update evaluator description text to use "Tuned Evaluators ([018a539](https://github.com/langchain-ai/langsmith-go/commit/018a5391b6eb26774fcf41f2273a13805a21252f))
* update offset parameter description to note 100000 limit ([d0e8552](https://github.com/langchain-ai/langsmith-go/commit/d0e8552f6bbf86b5ec7f9001b2cf0684e8fdf530))
* upgrade to Go 1.26.7 ([#100](https://github.com/langchain-ai/langsmith-go/issues/100)) ([d614156](https://github.com/langchain-ai/langsmith-go/commit/d614156074194b80f771842e9ce714210be51b25))


### Build System

* **deps:** bump google.golang.org/grpc from 1.81.1 to 1.82.1 in the go_modules group across 1 directory ([#99](https://github.com/langchain-ai/langsmith-go/issues/99)) ([cc9f907](https://github.com/langchain-ai/langsmith-go/commit/cc9f90773b369b0f5551c0ce560201f3250e1915))

## [0.25.6](https://github.com/langchain-ai/langsmith-go/compare/v0.25.5...v0.25.6) (2026-08-18)


### Features

* add trajectory_evaluators field to experiment config ([b4aa3e7](https://github.com/langchain-ai/langsmith-go/commit/b4aa3e795fa37c823f50176156c9253f3f665fe3))
* **engine:** answerable auto-resolution prompts, and a task that closes on verdicts ([b43132a](https://github.com/langchain-ai/langsmith-go/commit/b43132aead44a371b10b81759c890ebf2b69d2c5))
* **issues:** add trace_id filter to list issues endpoint ([06f395a](https://github.com/langchain-ai/langsmith-go/commit/06f395a9d22f8423f5abc5055cfd0a965bcfc507))
* **sandboxes:** add generate_download_url method for sandbox files ([28f317f](https://github.com/langchain-ai/langsmith-go/commit/28f317f3c6ad6aaa4d699e687e3738cd397399be))


### Bug Fixes

* **fleet:** route agent delete through the platform directories route [AB-3257] ([1f8d383](https://github.com/langchain-ai/langsmith-go/commit/1f8d383445cc0b14e0a13c860dd4953ab72cfd1e))
* send pagination cursors in POST bodies ([2617262](https://github.com/langchain-ai/langsmith-go/commit/261726220c6ce1efa1973e9f83ef010fcc28eebc))

## [0.25.5](https://github.com/langchain-ai/langsmith-go/compare/v0.25.4...v0.25.5) (2026-08-11)


### Features

* **dashboards:** attach v1→v2 chart conversion preview once per chart instead of per series ([6e727c0](https://github.com/langchain-ai/langsmith-go/commit/6e727c05d57159f7de347d6b3b7326cfac2923a5))
* **datasets:** return source thread id on examples ([4b4d758](https://github.com/langchain-ai/langsmith-go/commit/4b4d758446525398cc11dfe66777dba696e7e131))
* **examples:** migrate list_runs to the V2 runs API and add unit tests ([#95](https://github.com/langchain-ai/langsmith-go/issues/95)) ([c441aad](https://github.com/langchain-ai/langsmith-go/commit/c441aad22e39939d6552c1898c77f8363d06f711))
* **obs:** add feedback count to CRUD pane ([238b5c5](https://github.com/langchain-ai/langsmith-go/commit/238b5c5275cf49aca6f890b988ce4bbb6e6e5c26))
* **sandbox:** add ContextHubMount helper ([#96](https://github.com/langchain-ai/langsmith-go/issues/96)) ([6a423af](https://github.com/langchain-ai/langsmith-go/commit/6a423af55cc435b97f8bc481dc3f926b5fc0050c))
* **sandboxes:** Docker-style tags, names, and permissions for snapshots ([a610f6a](https://github.com/langchain-ai/langsmith-go/commit/a610f6a2a36f7f3ec12c1f96a9ebe5ce790e30e7))
* **threads:** add support for tree, trace, and thread filter in /v2/threads/query ([b50d074](https://github.com/langchain-ai/langsmith-go/commit/b50d0741116ebb5c042a5d2d7f1f5b4c4722d513))


### Bug Fixes

* **evaluators:** scope spend/traces/limits to the selected application [LSE-2754] ([1633e38](https://github.com/langchain-ai/langsmith-go/commit/1633e38125146a5b8f4ba22e529b7c5b777fa30c))
* **oauth:** resolve the token endpoint from the deployment metadata ([#93](https://github.com/langchain-ai/langsmith-go/issues/93)) ([41ca97c](https://github.com/langchain-ai/langsmith-go/commit/41ca97c6ae33cc17067c5c56987cc4869bdf7075))
* **sandboxes:** warn on memory-per-vCPU ratio violations and widen the tolerance ([f2d44b2](https://github.com/langchain-ai/langsmith-go/commit/f2d44b26d04df9c11861ccee8b318b02d22f6c27))


### Build System

* **deps:** bump google.golang.org/grpc ([4d43275](https://github.com/langchain-ai/langsmith-go/commit/4d432755a09a1cc51455bd28612853a14dfde092))
* **deps:** bump google.golang.org/grpc from 1.81.1 to 1.82.1 in the go_modules group across 1 directory ([#194](https://github.com/langchain-ai/langsmith-go/issues/194)) ([f93f526](https://github.com/langchain-ai/langsmith-go/commit/f93f526fe76ff50a16d0d096f8d78408137917ca))

## [0.25.4](https://github.com/langchain-ai/langsmith-go/compare/v0.25.3...v0.25.4) (2026-07-31)


### Bug Fixes

* **api:** document all five issue statuses on GET /v1/platform/issues ([eb622b5](https://github.com/langchain-ai/langsmith-go/commit/eb622b5fa207333e842d9c9e1765b30e7d905037))
* **runs:** drop the duplicated /v2 from the public shared runs query path ([8210437](https://github.com/langchain-ai/langsmith-go/commit/8210437a2f09865e50786298ebe08de5b84560dd))


### Chores

* deprecate legacy SmithDB-migration API endpoints and SDK methods ([aaf66aa](https://github.com/langchain-ai/langsmith-go/commit/aaf66aa03ddf216c4ea1a46b90ebaaee2f71af6d))
* note light-review expectation on generated SDK release PRs ([#92](https://github.com/langchain-ai/langsmith-go/issues/92)) ([39a0623](https://github.com/langchain-ai/langsmith-go/commit/39a0623dcb4f260e95be21f7a46884f6a911f6a6))

## [0.25.3](https://github.com/langchain-ai/langsmith-go/compare/v0.25.2...v0.25.3) (2026-07-30)


### Bug Fixes

* **sandbox:** count an acknowledged reattachment as progress ([#91](https://github.com/langchain-ai/langsmith-go/issues/91)) ([083d97c](https://github.com/langchain-ai/langsmith-go/commit/083d97c32009022e7c51c66c47eced3ecef42434))

## [0.25.2](https://github.com/langchain-ai/langsmith-go/compare/v0.25.1...v0.25.2) (2026-07-30)


### Documentation

* **feedback:** document session_id as required on feedback creation ([1bd2df3](https://github.com/langchain-ai/langsmith-go/commit/1bd2df3ca7ace5ac52b7f8e422cff502f0d2c792))

## [0.25.1](https://github.com/langchain-ai/langsmith-go/compare/v0.25.0...v0.25.1) (2026-07-30)


### Bug Fixes

* **annotation-queues:** document item endpoints at their served path ([ddd4e6a](https://github.com/langchain-ai/langsmith-go/commit/ddd4e6a8c6b929c1f372fa4b913a03ed73fdd79d))
* strip a trailing /api or /api/v1 from the configured base URL ([#89](https://github.com/langchain-ai/langsmith-go/issues/89)) ([368d234](https://github.com/langchain-ai/langsmith-go/commit/368d23465fdd9b9926114dd2cb910cab64ac5464))

## [0.25.0](https://github.com/langchain-ai/langsmith-go/compare/v0.24.0...v0.25.0) (2026-07-30)


### Features

* **annotation-queues:** rename items wire field session_id to project_id ([6b1d691](https://github.com/langchain-ai/langsmith-go/commit/6b1d691717f80d82eb30b261699b36c97cc49adb))
* expose annotation queue item APIs publicly [LSE-2550] ([1ba4eb3](https://github.com/langchain-ai/langsmith-go/commit/1ba4eb3a117b46e810cee6ba4b470810c4d22baf))
* **smith-go:** declare v2 endpoints under /api/v2 in the OpenAPI spec ([990c80a](https://github.com/langchain-ai/langsmith-go/commit/990c80a5756bc9f8564f823922a18b013c16cd81))


### Bug Fixes

* build, lint, and test failures (feat(smith-go): declare v2 endpoints under /api/v2 in the OpenAPI spec) ([377e1fa](https://github.com/langchain-ai/langsmith-go/commit/377e1fa94677f9f8a2e98e680f0d2212419106ee))
* **evaluators:** show an evaluator's current name wherever it's attached [LSE-2687] ([828ee4b](https://github.com/langchain-ai/langsmith-go/commit/828ee4b0ae4d4e2717858b19113827a78463ece1))
* remove internal annotation queue API docs ([41c4659](https://github.com/langchain-ai/langsmith-go/commit/41c4659deacff052d78d83a1bf0be71e0f55f810))
* **runs:** restore optional session on public dataset stats endpoint ([eca1f04](https://github.com/langchain-ai/langsmith-go/commit/eca1f040ff91133a2112cbac631d74b79ffd1803))
* **sandbox:** don't gate dataplane operations on lifecycle status ([#85](https://github.com/langchain-ai/langsmith-go/issues/85)) ([a72eda9](https://github.com/langchain-ai/langsmith-go/commit/a72eda9cc20f2f967dccd9d3e5de79b7e8806bbd))
* **sandbox:** retry WebSocket connect failures when starting a command ([#88](https://github.com/langchain-ai/langsmith-go/issues/88)) ([cb5e08c](https://github.com/langchain-ai/langsmith-go/commit/cb5e08cbebc198254258fd1b88acdd906678e814))

## [0.24.0](https://github.com/langchain-ai/langsmith-go/compare/v0.23.0...v0.24.0) (2026-07-27)


### Features

* **backend:** allow storing markdown / text blocks as charts in /v1/charts/{...} endpoints ([cecbd3f](https://github.com/langchain-ai/langsmith-go/commit/cecbd3fbffb6fd669944efdb757e75ec10249202))


### Bug Fixes

* **threads:** make trace_id in list_traces respect the selects contract ([3b596d2](https://github.com/langchain-ai/langsmith-go/commit/3b596d2fa16f2e1e969f45e7b3a1e6112c32de17))


### Chores

* **info:** remove legacy Python /info endpoint, serve from smith-go ([080c862](https://github.com/langchain-ai/langsmith-go/commit/080c862c30698b608327dfe4650d7e6b72f88282))

## [0.23.0](https://github.com/langchain-ai/langsmith-go/compare/v0.22.0...v0.23.0) (2026-07-23)


### Features

* **backend:** Allow storing grid layout to custom dashboards ([6cd7821](https://github.com/langchain-ai/langsmith-go/commit/6cd78210828a320fd22d2220006fd3518ad8a5b3))
* **backend:** update CRUD endpoint to allow retrieving / storing chart series metadata ([6d960a4](https://github.com/langchain-ai/langsmith-go/commit/6d960a4208323ce8c221177e3d307f52ec446de0))
* **host:** p50/p99 run queue wait-time chart in project monitoring [LSD-1547] ([986d99d](https://github.com/langchain-ai/langsmith-go/commit/986d99dde7f441bf7a85f1a7f8aa35137832e52e))
* **sandboxes:** free-form labels on sandboxes and snapshots ([65a3bc8](https://github.com/langchain-ai/langsmith-go/commit/65a3bc8d5df8e432eec9fce6f561c2cddbc48164))
* **sandboxes:** let proxy rules contribute sandbox env vars ([bbc4a24](https://github.com/langchain-ai/langsmith-go/commit/bbc4a24839a95049789dca37971a7ba23c9ba1ae))


### Bug Fixes

* **evaluators:** persist and wire through playground_settings_id for llm-as-judge oauth models [part of ENT-1402] ([9085eb7](https://github.com/langchain-ai/langsmith-go/commit/9085eb798ae6ec52537c909ae713ecfc3a42a777))
* **runs:** require session in POST /runs/stats ([beaef39](https://github.com/langchain-ai/langsmith-go/commit/beaef392cb387fc31e3ccf461e315c4872cd2f19))
* support last_queued_at in v2 runs query ([38917cb](https://github.com/langchain-ai/langsmith-go/commit/38917cbb47f616a5646095d22274aea8b4967b47))


### Reverts

* **runs:** require session in POST /runs/stats ([ec94123](https://github.com/langchain-ai/langsmith-go/commit/ec94123c1540af5cba9fb30ed7b069e6e94208ad))


### Refactors

* **runs:** remove SmithDB v2 endpoint flag [LSO-3391] ([94df746](https://github.com/langchain-ai/langsmith-go/commit/94df746124337d369cad60ef0e69121d6484512a))

## [0.22.0](https://github.com/langchain-ai/langsmith-go/compare/v0.21.1...v0.22.0) (2026-07-20)


### Features

* **runs:** add GET /v2/runs/{run_id}/url endpoint and SDK runs.get_url method ([1096438](https://github.com/langchain-ai/langsmith-go/commit/10964388b624719b5a74a0ad1039dec8e03c4f2a))

## [0.21.1](https://github.com/langchain-ai/langsmith-go/compare/v0.21.0...v0.21.1) (2026-07-17)


### Chores

* deprecated Emit() to String() ([#166](https://github.com/langchain-ai/langsmith-go/issues/166)) ([1a2b73a](https://github.com/langchain-ai/langsmith-go/commit/1a2b73a9a18d363475ed60c8ba46c3f3d850264c))

## [0.21.0](https://github.com/langchain-ai/langsmith-go/compare/v0.20.2...v0.21.0) (2026-07-17)


### Features

* **runs/v2:** make start_time optional in GET /v2/runs/:id ([18155e7](https://github.com/langchain-ai/langsmith-go/commit/18155e7b00d755d98584bd7191d2ae857e0f2f00))


### Documentation

* minor rewording of List Commits endpoint description ([f3c5e9c](https://github.com/langchain-ai/langsmith-go/commit/f3c5e9ce4c354c87c9b2390d5314e835a8774781))

## [0.20.2](https://github.com/langchain-ai/langsmith-go/compare/v0.20.1...v0.20.2) (2026-07-17)


### Chores

* new unshare endpoint that doesn't require lookup ([2908774](https://github.com/langchain-ai/langsmith-go/commit/29087746fc3d5577c670efe396568e697b29bd93))

## [0.20.1](https://github.com/langchain-ai/langsmith-go/compare/v0.20.0...v0.20.1) (2026-07-16)


### Bug Fixes

* parse large SSE events for response usage ([b1221bd](https://github.com/langchain-ai/langsmith-go/commit/b1221bdd31b7986959bd1c0a41a9cce79de78e09))
* parse large SSE events for response usage ([#160](https://github.com/langchain-ai/langsmith-go/issues/160)) ([2f60fd3](https://github.com/langchain-ai/langsmith-go/commit/2f60fd3acaa05c5da2bf3a33790ea5af5fc73c60))

## [0.20.0](https://github.com/langchain-ai/langsmith-go/compare/v0.19.0...v0.20.0) (2026-07-15)


### Features

* **context-hub:** fire commit webhook and deliver async ([a9b00f3](https://github.com/langchain-ai/langsmith-go/commit/a9b00f35b5127f025b59869696be3558e2925ded))
* **runs-stats:** forward reference_example and reference_dataset_id to SmithDB ([91020ca](https://github.com/langchain-ai/langsmith-go/commit/91020ca86923146eb2da329733ca8cb527b6b695))
* **sandboxes:** add preserve_memory_on_stop create attribute ([e6f6758](https://github.com/langchain-ai/langsmith-go/commit/e6f675879d8f4830e440a641762e019152b012ca))


### Chores

* update smithdb proto generated code ([ae90fd5](https://github.com/langchain-ai/langsmith-go/commit/ae90fd5e88ee075fcfd39ef63e3f960807b1a780))

## [0.19.0](https://github.com/langchain-ai/langsmith-go/compare/v0.18.2...v0.19.0) (2026-07-14)


### Features

* **dashboards:** convert prebuilts to v2 charts on clone [LSO-3306, LSO-3322] ([6632d79](https://github.com/langchain-ai/langsmith-go/commit/6632d7943e646d8830f17d8c06fcb62731129e60))
* **evaluators:** expose is_managed on Go evaluator reads [LSE-2532] ([0fca76d](https://github.com/langchain-ai/langsmith-go/commit/0fca76d59cfeb81a2c039235ca449c10981f78e8))


### Bug Fixes

* **smith-go:** default time bounds for POST /v2/threads/query ([ef3b87d](https://github.com/langchain-ai/langsmith-go/commit/ef3b87d536d8a61dc8d493e18d4f45571e3c7fc7))
* **smith-sdks:** name thread stats response model ThreadStats ([9568867](https://github.com/langchain-ai/langsmith-go/commit/9568867746c5c56966427e1f71126226951867cf))
* update golang.org/x/crypto to v0.52.0 ([#76](https://github.com/langchain-ai/langsmith-go/issues/76)) ([34adfef](https://github.com/langchain-ai/langsmith-go/commit/34adfefe2a1a220791ee4cb79581b73d6bde0058))


### Refactors

* **sandboxes:** make context hub sync a generic mount ([cb4c9ae](https://github.com/langchain-ai/langsmith-go/commit/cb4c9aec96804743c8a5470c273359163eea515c))


### Build System

* **deps:** bump golang.org/x/crypto from 0.51.0 to 0.52.0 in the go_modules group across 1 directory ([#75](https://github.com/langchain-ai/langsmith-go/issues/75)) ([4863ff3](https://github.com/langchain-ai/langsmith-go/commit/4863ff368afa0437e8183bf4e1ae024343bfa311))

## [0.18.2](https://github.com/langchain-ai/langsmith-go/compare/v0.18.1...v0.18.2) (2026-07-10)


### Bug Fixes

* explicit profile replaces current_profile (tenant, base URL, auth) ([#72](https://github.com/langchain-ai/langsmith-go/issues/72)) ([73b42f1](https://github.com/langchain-ai/langsmith-go/commit/73b42f17d22ab3a2ebfbd51493851dc6d1bc60e0))

## [0.18.1](https://github.com/langchain-ai/langsmith-go/compare/v0.18.0...v0.18.1) (2026-07-08)


### Documentation

* **runs:** document that limit does not apply when querying by trace ID ([1b466fe](https://github.com/langchain-ai/langsmith-go/commit/1b466fe2b31d7576b01528dcc63a413237f0880b))

## [0.18.0](https://github.com/langchain-ai/langsmith-go/compare/v0.17.0...v0.18.0) (2026-07-08)


### ⚠ BREAKING CHANGES

* **stainless:** skip sessions resource for python and typescript

### Features

* **managed-eval:** expose is_managed_evaluator on run-rule read/write paths ([74c4176](https://github.com/langchain-ai/langsmith-go/commit/74c41769bf0a10073edf9e9c732d92811ca6e67b))
* **smith-sdks:** expose threads and traces v2 endpoints in public SDK ([138b727](https://github.com/langchain-ai/langsmith-go/commit/138b727751f263b8e1d2d45b6b23ce077db4d18d))
* **stainless:** skip sessions resource for python and typescript ([e44bc58](https://github.com/langchain-ai/langsmith-go/commit/e44bc583f1997bf1d911e76b0956c0e756e3e1ed))


### Bug Fixes

* restore title/additionalProperties on v2 RunResponse JSON fields for Stainless ([13ecdcf](https://github.com/langchain-ai/langsmith-go/commit/13ecdcfdc152f7c58ae5349894b7383f8f5db8df))
* **smith-sdks:** remove dead retrieve_thread_preview SDK mapping ([0cf8801](https://github.com/langchain-ai/langsmith-go/commit/0cf88019bd2b978e03e3d28eb18465a3c85a77a2))
* **smith-sdks:** rename dataset runs POST methods from create to query ([2fabf94](https://github.com/langchain-ai/langsmith-go/commit/2fabf9471e847bb9549c9cf5b103432c441d773d))

## [0.17.0](https://github.com/langchain-ai/langsmith-go/compare/v0.16.1...v0.17.0) (2026-07-02)


### ⚠ BREAKING CHANGES

* disallow run_count session sort

### Features

* add GET endpoint to retrieve single workspace by id [closes ENT-508] ([0ca6712](https://github.com/langchain-ai/langsmith-go/commit/0ca6712d9583954517864e2f873f2825369d8746))


### Bug Fixes

* **integration:** update test types after run model rename ([#58](https://github.com/langchain-ai/langsmith-go/issues/58)) ([fe4118d](https://github.com/langchain-ai/langsmith-go/commit/fe4118d52c270b79767e2ed9f0a72d43dec518a4))


### Chores

* **examples:** dual-write source run lookup coordinates in Python ([faf14a6](https://github.com/langchain-ai/langsmith-go/commit/faf14a64b9e116950f808657495714f1f2f8af04))
* fix linter ([ed32aec](https://github.com/langchain-ai/langsmith-go/commit/ed32aec2bc870f421637ca1a87da8543c5bf8169))
* **stainless:** rename run models in runs resource ([9762121](https://github.com/langchain-ai/langsmith-go/commit/97621217812747a5c147bee8789c550dc737f9f7))


### Refactors

* disallow run_count session sort ([fb89237](https://github.com/langchain-ai/langsmith-go/commit/fb89237602d409599a2459cf7df4d89aca8f2ece))


### Build System

* **deps:** bump the major group with 4 updates ([#61](https://github.com/langchain-ai/langsmith-go/issues/61)) ([828c3b6](https://github.com/langchain-ai/langsmith-go/commit/828c3b6684a652f518f16024b2db59c5de10d9d2))
* **deps:** bump the minor-and-patch group with 8 updates ([#62](https://github.com/langchain-ai/langsmith-go/issues/62)) ([23b20a6](https://github.com/langchain-ai/langsmith-go/commit/23b20a641877c48abd4fec09a3b89826be239ba3))

## [0.16.1](https://github.com/langchain-ai/langsmith-go/compare/v0.16.0...v0.16.1) (2026-06-29)


### Bug Fixes

* trigger release for [#137](https://github.com/langchain-ai/langsmith-go/issues/137) (openai tier fanout) ([#140](https://github.com/langchain-ai/langsmith-go/issues/140)) ([fd0878a](https://github.com/langchain-ai/langsmith-go/commit/fd0878ab741b3aef02fcc3f145afcd05198c2e30))

## [0.16.0](https://github.com/langchain-ai/langsmith-go/compare/v0.15.0...v0.16.0) (2026-06-24)


### ⚠ BREAKING CHANGES

* **sandboxes:** default S3 mount endpoint

### Features

* **runs/v2:** expose runs v2 endpoints publicly with stainless config ([116cff9](https://github.com/langchain-ai/langsmith-go/commit/116cff975d008ad78c5f1fcfda49d89a72f5ee9e))
* **stats:** add include_details param to /runs/stats for backwards compat ([76eecdc](https://github.com/langchain-ai/langsmith-go/commit/76eecdc070b482ce2bd244b90dcb2162cf4d3a5d))


### Bug Fixes

* **sandboxes:** default S3 mount endpoint ([f7b0fed](https://github.com/langchain-ai/langsmith-go/commit/f7b0fedd799b8f0a876f1674b8b9660f531dffa5))


### Chores

* **smith-sdks:** update Java SDK stainless custom-code tracking file ([6312b44](https://github.com/langchain-ai/langsmith-go/commit/6312b44ffda8579b2d79774f21a1eddcabce7acb))


### Refactors

* rename field to match prev trace retention fields ([d536413](https://github.com/langchain-ai/langsmith-go/commit/d53641363ee9aff2884518e51cccf831e5b01f9d))

## [0.15.0](https://github.com/langchain-ai/langsmith-go/compare/v0.14.2...v0.15.0) (2026-06-18)


### ⚠ BREAKING CHANGES

* **sandboxes:** add gcs bucket mounts
* **sandboxes:** add ArtifactFS git mounts
* **sandboxes:** add ArtifactFS git mounts
* **sandboxes:** add gcs bucket mounts

### Features

* **abac:** add tag_value_ids to dataset creation endpoints ([93584f8](https://github.com/langchain-ai/langsmith-go/commit/93584f846fc3e5fe8e7a84f86ca10b5f9b9283b4))
* **abac:** add tag_value_ids to dataset creation endpoints ([8266323](https://github.com/langchain-ai/langsmith-go/commit/82663235ad1f136a2a7b64bc66ecb28440898c88))
* **abac:** add tag_value_ids to prompt creation endpoints [ENT-1176] ([93584f8](https://github.com/langchain-ai/langsmith-go/commit/93584f846fc3e5fe8e7a84f86ca10b5f9b9283b4))
* **abac:** add tag_value_ids to prompt creation endpoints [ENT-1176] ([313b627](https://github.com/langchain-ai/langsmith-go/commit/313b627419446c533d52ce7935e72c59c5a94d75))
* **abac:** add tag_value_ids to tracer session creation ([93584f8](https://github.com/langchain-ai/langsmith-go/commit/93584f846fc3e5fe8e7a84f86ca10b5f9b9283b4))
* **abac:** add tag_value_ids to tracer session creation ([313b627](https://github.com/langchain-ai/langsmith-go/commit/313b627419446c533d52ce7935e72c59c5a94d75))
* Add config for standard pagination ([93584f8](https://github.com/langchain-ai/langsmith-go/commit/93584f846fc3e5fe8e7a84f86ca10b5f9b9283b4))
* Add config for standard pagination ([313b627](https://github.com/langchain-ai/langsmith-go/commit/313b627419446c533d52ce7935e72c59c5a94d75))
* Add config for standard pagination ([6cb0b0b](https://github.com/langchain-ai/langsmith-go/commit/6cb0b0b48740328b4f5ab76bfe949a8afe485c03))
* add responses/compact tracing to openai responses ([#40](https://github.com/langchain-ai/langsmith-go/issues/40)) ([fecdc69](https://github.com/langchain-ai/langsmith-go/commit/fecdc69ad53b8ae594b589b3273b0a28e90abc57))
* add responses/compact tracing to openai responses ([#40](https://github.com/langchain-ai/langsmith-go/issues/40)) ([8f412d0](https://github.com/langchain-ai/langsmith-go/commit/8f412d0930787eccff7482c656ad28ec1aabc071))
* adding time to first token for experiment metrics ([93584f8](https://github.com/langchain-ai/langsmith-go/commit/93584f846fc3e5fe8e7a84f86ca10b5f9b9283b4))
* adding time to first token for experiment metrics ([313b627](https://github.com/langchain-ai/langsmith-go/commit/313b627419446c533d52ce7935e72c59c5a94d75))
* adding time to first token for experiment metrics ([9478cd5](https://github.com/langchain-ai/langsmith-go/commit/9478cd5dd6686a22fa564c6756f6d0b95dba66c2))
* allow feedback creation to skip trace retention upgrade ([fecdc69](https://github.com/langchain-ai/langsmith-go/commit/fecdc69ad53b8ae594b589b3273b0a28e90abc57))
* allow feedback creation to skip trace retention upgrade ([38966c2](https://github.com/langchain-ai/langsmith-go/commit/38966c2c0b2356a316863e51bdff99ba42c36c8e))
* **backend:** allow retrieving and storing V2 charts in database [LSO-2799] ([93584f8](https://github.com/langchain-ai/langsmith-go/commit/93584f846fc3e5fe8e7a84f86ca10b5f9b9283b4))
* **backend:** allow retrieving and storing V2 charts in database [LSO-2799] ([5366978](https://github.com/langchain-ai/langsmith-go/commit/5366978e1c292a79c852d342cc21d33b2c5a9d8b))
* end-to-end OAuth bearer for Playground [part of ENT-760] ([93584f8](https://github.com/langchain-ai/langsmith-go/commit/93584f846fc3e5fe8e7a84f86ca10b5f9b9283b4))
* end-to-end OAuth bearer for Playground [part of ENT-760] ([69c7404](https://github.com/langchain-ai/langsmith-go/commit/69c74042fc3d99e6572001b410cea846e5fe2ff1))
* **fleet:** frontend passes typed fields (closes AB-000) ([93584f8](https://github.com/langchain-ai/langsmith-go/commit/93584f846fc3e5fe8e7a84f86ca10b5f9b9283b4))
* **fleet:** frontend passes typed fields (closes AB-000) ([313b627](https://github.com/langchain-ai/langsmith-go/commit/313b627419446c533d52ce7935e72c59c5a94d75))
* **group-stats:** back thread stats with SmithDB ([fecdc69](https://github.com/langchain-ai/langsmith-go/commit/fecdc69ad53b8ae594b589b3273b0a28e90abc57))
* **group-stats:** back thread stats with SmithDB ([b12e7f0](https://github.com/langchain-ai/langsmith-go/commit/b12e7f0edb82173a7f4b84b2c12f3e4869b1e261))
* **hub:** add include_owners to repos list for Fleet [closes AB-2537] ([93584f8](https://github.com/langchain-ai/langsmith-go/commit/93584f846fc3e5fe8e7a84f86ca10b5f9b9283b4))
* **hub:** add include_owners to repos list for Fleet [closes AB-2537] ([313b627](https://github.com/langchain-ai/langsmith-go/commit/313b627419446c533d52ce7935e72c59c5a94d75))
* **hub:** add include_owners to repos list for Fleet [closes AB-2537] ([4e58829](https://github.com/langchain-ai/langsmith-go/commit/4e588294406947373fce4f04bf85b846a938d923))
* make online evaluator retention opt-in (backend) ([93584f8](https://github.com/langchain-ai/langsmith-go/commit/93584f846fc3e5fe8e7a84f86ca10b5f9b9283b4))
* make online evaluator retention opt-in (backend) ([6c91ed7](https://github.com/langchain-ai/langsmith-go/commit/6c91ed7f777decc039eb0bd47f14d357e13f5d66))
* **run-rules:** per-action trace-retention control for automations ([fecdc69](https://github.com/langchain-ai/langsmith-go/commit/fecdc69ad53b8ae594b589b3273b0a28e90abc57))
* **run-rules:** per-action trace-retention control for automations [LSO-2749] ([93584f8](https://github.com/langchain-ai/langsmith-go/commit/93584f846fc3e5fe8e7a84f86ca10b5f9b9283b4))
* **run-rules:** per-action trace-retention control for automations [LSO-2749] ([647609d](https://github.com/langchain-ai/langsmith-go/commit/647609d86b2b7386bb430856339cd689d1f43210))
* **sandboxes:** add ArtifactFS git mounts ([93584f8](https://github.com/langchain-ai/langsmith-go/commit/93584f846fc3e5fe8e7a84f86ca10b5f9b9283b4))
* **sandboxes:** add ArtifactFS git mounts ([2da0446](https://github.com/langchain-ai/langsmith-go/commit/2da04463cc600fc4b8d5da7be3e0ca0294f61770))
* **sandboxes:** add GCP proxy auth flow ([93584f8](https://github.com/langchain-ai/langsmith-go/commit/93584f846fc3e5fe8e7a84f86ca10b5f9b9283b4))
* **sandboxes:** add GCP proxy auth flow ([33efd4b](https://github.com/langchain-ai/langsmith-go/commit/33efd4b7008aaef2e60135321534ee33e4abf39b))
* **sandboxes:** add gcs bucket mounts ([93584f8](https://github.com/langchain-ai/langsmith-go/commit/93584f846fc3e5fe8e7a84f86ca10b5f9b9283b4))
* **sandboxes:** add gcs bucket mounts ([375d6bc](https://github.com/langchain-ai/langsmith-go/commit/375d6bc7ff0e91da3f903a7fc45c10539a6dea9b))
* **sandboxes:** add sandbox env var support ([93584f8](https://github.com/langchain-ai/langsmith-go/commit/93584f846fc3e5fe8e7a84f86ca10b5f9b9283b4))
* **sandboxes:** add sandbox env var support ([313b627](https://github.com/langchain-ai/langsmith-go/commit/313b627419446c533d52ce7935e72c59c5a94d75))
* **sandboxes:** filter lists by creator [INF-1492] ([93584f8](https://github.com/langchain-ai/langsmith-go/commit/93584f846fc3e5fe8e7a84f86ca10b5f9b9283b4))
* **sandboxes:** filter lists by creator [INF-1492] ([313b627](https://github.com/langchain-ai/langsmith-go/commit/313b627419446c533d52ce7935e72c59c5a94d75))
* **sandboxes:** set AWS proxy compatibility env ([93584f8](https://github.com/langchain-ai/langsmith-go/commit/93584f846fc3e5fe8e7a84f86ca10b5f9b9283b4))
* **sandboxes:** set AWS proxy compatibility env ([313b627](https://github.com/langchain-ai/langsmith-go/commit/313b627419446c533d52ce7935e72c59c5a94d75))
* **sandboxes:** snapshot memory from stopped boxes + honor restore_memory in v2 [INF-0000] ([93584f8](https://github.com/langchain-ai/langsmith-go/commit/93584f846fc3e5fe8e7a84f86ca10b5f9b9283b4))
* **sandboxes:** snapshot memory from stopped boxes + honor restore_memory in v2 [INF-0000] ([313b627](https://github.com/langchain-ai/langsmith-go/commit/313b627419446c533d52ce7935e72c59c5a94d75))
* **sandboxes:** snapshot memory from stopped boxes + honor restore_memory in v2 [INF-0000] ([d8a32fc](https://github.com/langchain-ai/langsmith-go/commit/d8a32fcaf5f3406237c42f956d7eab15e8e9b07f))


### Bug Fixes

* **evaluators:** show code evaluator trace counts [LSE-2359] ([93584f8](https://github.com/langchain-ai/langsmith-go/commit/93584f846fc3e5fe8e7a84f86ca10b5f9b9283b4))
* **evaluators:** show code evaluator trace counts [LSE-2359] ([b54b94c](https://github.com/langchain-ai/langsmith-go/commit/b54b94cc100374df31ffc56f7796567f98bdc36c))
* **sandboxes:** use built-in gcp proxy host matching ([15bfbfa](https://github.com/langchain-ai/langsmith-go/commit/15bfbfae965a1814da0262fdcafb6cab5c252cb8))
* **sandboxes:** use built-in gcp proxy host matching ([7f1026d](https://github.com/langchain-ai/langsmith-go/commit/7f1026d665dd0223407c46f6ff8ac0a429f76f56))


### Chores

* add Release Please GitHub Actions workflow ([#18](https://github.com/langchain-ai/langsmith-go/issues/18)) ([93584f8](https://github.com/langchain-ai/langsmith-go/commit/93584f846fc3e5fe8e7a84f86ca10b5f9b9283b4))
* add Release Please GitHub Actions workflow ([#18](https://github.com/langchain-ai/langsmith-go/issues/18)) ([313b627](https://github.com/langchain-ai/langsmith-go/commit/313b627419446c533d52ce7935e72c59c5a94d75))
* add Release Please GitHub Actions workflow ([#18](https://github.com/langchain-ai/langsmith-go/issues/18)) ([b5d5135](https://github.com/langchain-ai/langsmith-go/commit/b5d513516e727592fe9a6fd948b9c3a3e6250809))
* **fleet:** add param to list threads [closes AB-2522] ([93584f8](https://github.com/langchain-ai/langsmith-go/commit/93584f846fc3e5fe8e7a84f86ca10b5f9b9283b4))
* **fleet:** add param to list threads [closes AB-2522] ([313b627](https://github.com/langchain-ai/langsmith-go/commit/313b627419446c533d52ce7935e72c59c5a94d75))
* revert "Build SDK" ([#24](https://github.com/langchain-ai/langsmith-go/issues/24)) ([93584f8](https://github.com/langchain-ai/langsmith-go/commit/93584f846fc3e5fe8e7a84f86ca10b5f9b9283b4))
* revert "Build SDK" ([#24](https://github.com/langchain-ai/langsmith-go/issues/24)) ([313b627](https://github.com/langchain-ai/langsmith-go/commit/313b627419446c533d52ce7935e72c59c5a94d75))
* revert "Build SDK" ([#24](https://github.com/langchain-ai/langsmith-go/issues/24)) ([6027dd5](https://github.com/langchain-ai/langsmith-go/commit/6027dd5dd60c5d16cdbb92b2a4fde39f0e2d7c29))
* SDK release (next → main) ([#4](https://github.com/langchain-ai/langsmith-go/issues/4)) ([93584f8](https://github.com/langchain-ai/langsmith-go/commit/93584f846fc3e5fe8e7a84f86ca10b5f9b9283b4))
* SDK release (next → main) ([#4](https://github.com/langchain-ai/langsmith-go/issues/4)) ([313b627](https://github.com/langchain-ai/langsmith-go/commit/313b627419446c533d52ce7935e72c59c5a94d75))
* standardize stlc workflow filenames and names ([#37](https://github.com/langchain-ai/langsmith-go/issues/37)) ([93584f8](https://github.com/langchain-ai/langsmith-go/commit/93584f846fc3e5fe8e7a84f86ca10b5f9b9283b4))
* standardize stlc workflow filenames and names ([#37](https://github.com/langchain-ai/langsmith-go/issues/37)) ([23d09e6](https://github.com/langchain-ai/langsmith-go/commit/23d09e6b2f442e4e6fdeac7bddb47b655cf564b3))


### Refactors

* **playground:** remove legacy experiment endpoints [LSO-2230] ([93584f8](https://github.com/langchain-ai/langsmith-go/commit/93584f846fc3e5fe8e7a84f86ca10b5f9b9283b4))
* **playground:** remove legacy experiment endpoints [LSO-2230] ([313b627](https://github.com/langchain-ai/langsmith-go/commit/313b627419446c533d52ce7935e72c59c5a94d75))

## 0.14.2 (2026-06-09)

Full Changelog: [v0.14.1...v0.14.2](https://github.com/langchain-ai/langsmith-go/compare/v0.14.1...v0.14.2)

### Features

* **api:** api update ([7b3f152](https://github.com/langchain-ai/langsmith-go/commit/7b3f1526abeb72b6234bc83490e4b0c4e2e19aa7))
* **api:** api update ([9272f4a](https://github.com/langchain-ai/langsmith-go/commit/9272f4a081802422af18303c4ac399ea8e6f3404))
* **api:** api update ([80b32c4](https://github.com/langchain-ai/langsmith-go/commit/80b32c4f0b66e08a0f1896e942a1ec193f620e87))
* **api:** api update ([a20f9ad](https://github.com/langchain-ai/langsmith-go/commit/a20f9ada80cc6d1a39daee97440033e90d583172))

## 0.14.1 (2026-06-04)

Full Changelog: [v0.14.0...v0.14.1](https://github.com/langchain-ai/langsmith-go/compare/v0.14.0...v0.14.1)

### Features

* **api:** api update ([9458e67](https://github.com/langchain-ai/langsmith-go/commit/9458e67e6c3ab868ae085236ee87d026cfaa3cf0))
* **api:** api update ([d4408a1](https://github.com/langchain-ai/langsmith-go/commit/d4408a121d69a573b048c6a4e828c9910ce27a2b))
* **api:** api update ([6104c3b](https://github.com/langchain-ai/langsmith-go/commit/6104c3bc724319ad1ba83f7e51b45dfc726b1948))
* **api:** api update ([83734e4](https://github.com/langchain-ai/langsmith-go/commit/83734e47d233ab856119e9bac280d0992c11ff1a))
* **api:** api update ([aa2c032](https://github.com/langchain-ai/langsmith-go/commit/aa2c032ca6357d2a7df2f74c82a8c73b514c1143))

## 0.14.0 (2026-05-27)

Full Changelog: [v0.13.1...v0.14.0](https://github.com/langchain-ai/langsmith-go/compare/v0.13.1...v0.14.0)

### Features

* **api:** api update ([010ee31](https://github.com/langchain-ai/langsmith-go/commit/010ee3126cbefd7fff3523d065d62e243ed44977))
* **api:** api update ([995bf63](https://github.com/langchain-ai/langsmith-go/commit/995bf638bf9f8f2dc534cff2e2fe606719e49e99))

## 0.13.1 (2026-05-22)

Full Changelog: [v0.13.0...v0.13.1](https://github.com/langchain-ai/langsmith-go/compare/v0.13.0...v0.13.1)

### Bug Fixes

* openai: support `response.incomplete` status ([#99](https://github.com/langchain-ai/langsmith-go/issues/99)) ([cf3bf60](https://github.com/langchain-ai/langsmith-go/commit/cf3bf60dad4aa2fa4d8bf871b155e713bff07d84))

## 0.13.0 (2026-05-22)

Full Changelog: [v0.12.0...v0.13.0](https://github.com/langchain-ai/langsmith-go/compare/v0.12.0...v0.13.0)

### Features

* **api:** api update ([83864b4](https://github.com/langchain-ai/langsmith-go/commit/83864b4fa04c9f484347ddc0935c2178a0546ae6))


### Bug Fixes

* **auth:** add OAuth user ID header from JWT ([#98](https://github.com/langchain-ai/langsmith-go/issues/98)) ([49e4fd1](https://github.com/langchain-ai/langsmith-go/commit/49e4fd164b039c63bf5b090f74651e10c37a69be))
* **auth:** lock OAuth profile refreshes ([#97](https://github.com/langchain-ai/langsmith-go/issues/97)) ([5e6de52](https://github.com/langchain-ai/langsmith-go/commit/5e6de52a5576ea2e42ea1823f6851ffcd72050d5))

## 0.12.0 (2026-05-19)

Full Changelog: [v0.11.0...v0.12.0](https://github.com/langchain-ai/langsmith-go/compare/v0.11.0...v0.12.0)

### Features

* **api:** api update ([0c7af31](https://github.com/langchain-ai/langsmith-go/commit/0c7af31cb3b3d1ba3675e9787094d773fb901a41))
* **api:** api update ([b1fae6c](https://github.com/langchain-ai/langsmith-go/commit/b1fae6c4a9e7e3ce88c582afc78eaeb930add51e))
* **api:** api update ([47164c4](https://github.com/langchain-ai/langsmith-go/commit/47164c4ca853ed51137675839762a3c178c961aa))
* **sandbox:** default create to server runtime ([#92](https://github.com/langchain-ai/langsmith-go/issues/92)) ([89a0fae](https://github.com/langchain-ai/langsmith-go/commit/89a0fae142cd7bd51ae4571ba90b14db0ac4f23e))

## 0.11.0 (2026-05-12)

Full Changelog: [v0.10.0...v0.11.0](https://github.com/langchain-ai/langsmith-go/compare/v0.10.0...v0.11.0)

### Features

* **api:** api update ([73eda1e](https://github.com/langchain-ai/langsmith-go/commit/73eda1eba07a8472bc64f33cfd3c9cc5e90d1d2c))
* **api:** api update ([352e0fe](https://github.com/langchain-ai/langsmith-go/commit/352e0fe3320e843810574ba40961aa5a899bfdf6))
* **api:** api update ([7f92f2d](https://github.com/langchain-ai/langsmith-go/commit/7f92f2d45907613d2893850d7fb2b71d27726063))
* openai: add tool calls to `/responses` ([#88](https://github.com/langchain-ai/langsmith-go/issues/88)) ([a4a374a](https://github.com/langchain-ai/langsmith-go/commit/a4a374a798a8b5734199317fa6fa4187f81bb8b0))


### Bug Fixes

* type RunStats cost fields as float64, not string ([#90](https://github.com/langchain-ai/langsmith-go/issues/90)) ([8c3e934](https://github.com/langchain-ai/langsmith-go/commit/8c3e934887b918073ba9bd0af7c2b74394e9dc44))

## 0.10.0 (2026-05-10)

Full Changelog: [v0.9.4...v0.10.0](https://github.com/langchain-ai/langsmith-go/compare/v0.9.4...v0.10.0)

### Features

* **api:** api update ([f5cd01b](https://github.com/langchain-ai/langsmith-go/commit/f5cd01b5a28a97159266db12855770085022a6bc))
* **api:** api update ([d9ea784](https://github.com/langchain-ai/langsmith-go/commit/d9ea7844591ac1c55fff39623854a91c506276ed))
* **api:** api update ([c3a03c0](https://github.com/langchain-ai/langsmith-go/commit/c3a03c04f4b17628232169b19013d79d302fded6))
* **api:** api update ([48d267b](https://github.com/langchain-ai/langsmith-go/commit/48d267b2690a0b24ae6fde9cd22d42665d2a1b83))


### Bug Fixes

* **go:** avoid panic when http.DefaultTransport is wrapped ([f481a00](https://github.com/langchain-ai/langsmith-go/commit/f481a005dabc8fb7115a289fa805b80b80deb832))


### Chores

* redact api-key headers in debug logs ([e3add2c](https://github.com/langchain-ai/langsmith-go/commit/e3add2cfc0982c78935bb2b91e29711f0aadba41))

## 0.9.4 (2026-05-06)

Full Changelog: [v0.9.3...v0.9.4](https://github.com/langchain-ai/langsmith-go/compare/v0.9.3...v0.9.4)

### Bug Fixes

* gemini intermediate tool use ([#77](https://github.com/langchain-ai/langsmith-go/issues/77)) ([bd778e3](https://github.com/langchain-ai/langsmith-go/commit/bd778e312b7015a1254c3a9e9cb08e60838cb8b0))

## 0.9.3 (2026-05-06)

Full Changelog: [v0.10.0...v0.9.3](https://github.com/langchain-ai/langsmith-go/compare/v0.10.0...v0.9.3)

### Features

* add insights fetching to go sdk ([#40](https://github.com/langchain-ai/langsmith-go/issues/40)) ([21bbebd](https://github.com/langchain-ai/langsmith-go/commit/21bbebdf871402fb3faf11de658cacc5903dc0d1))
* added additional unit, integration, and build tests ([#35](https://github.com/langchain-ai/langsmith-go/issues/35)) ([04d6459](https://github.com/langchain-ai/langsmith-go/commit/04d6459c5b3360ba5b480b47942ca0afcc1bd305))
* added high level tracer initialization ([#21](https://github.com/langchain-ai/langsmith-go/issues/21)) ([031e9e8](https://github.com/langchain-ai/langsmith-go/commit/031e9e89a644ca7e5ca518e3c8bbec50461e0585))
* added tracing with go openai client ([#16](https://github.com/langchain-ai/langsmith-go/issues/16)) ([49d5dce](https://github.com/langchain-ai/langsmith-go/commit/49d5dce40aced07d8fef90dd4bcc5eb6391221fc))
* **api:** add go target ([07c2406](https://github.com/langchain-ai/langsmith-go/commit/07c240666a7c39e1d684090b20286dd3e5dae6ec))
* emit new_token span event on first content delta in streaming wrappers ([#67](https://github.com/langchain-ai/langsmith-go/issues/67)) ([54da463](https://github.com/langchain-ai/langsmith-go/commit/54da46347b7fb28e2c6df6aa535ba6a98790f533))
* load LangSmith profile auth in client ([#53](https://github.com/langchain-ai/langsmith-go/issues/53)) ([f15e14e](https://github.com/langchain-ai/langsmith-go/commit/f15e14e16b5e67a688b900e59ffc3e9f134c0a98))
* multipart ingestion ([#36](https://github.com/langchain-ai/langsmith-go/issues/36)) ([ff6f440](https://github.com/langchain-ai/langsmith-go/commit/ff6f440535e77ebcf805fd5a2fb589df23b135fb))
* **sandbox:** expose console command controls ([#85](https://github.com/langchain-ai/langsmith-go/issues/85)) ([d04e4ed](https://github.com/langchain-ai/langsmith-go/commit/d04e4ed15038ec6b0344f130f64a11d724167eb2))


### Bug Fixes

* added fix for missing thread token counts ([#19](https://github.com/langchain-ai/langsmith-go/issues/19)) ([6c54b0f](https://github.com/langchain-ai/langsmith-go/commit/6c54b0fbac81a2df9b0de9d38f3e3fd54180637d))


### Reverts

* load LangSmith profile auth in client ([#65](https://github.com/langchain-ai/langsmith-go/issues/65)) ([03d2f40](https://github.com/langchain-ai/langsmith-go/commit/03d2f400a3bedca1e131a6197f1e19dfed58eee3))


### Chores

* dependabot ([#26](https://github.com/langchain-ai/langsmith-go/issues/26)) ([02b58a3](https://github.com/langchain-ai/langsmith-go/commit/02b58a3fc5f16b551a0ec87b7017b0eb5f282a66))
* **deps:** bump go.opentelemetry.io/otel/sdk ([#33](https://github.com/langchain-ai/langsmith-go/issues/33)) ([675dfba](https://github.com/langchain-ai/langsmith-go/commit/675dfba4834e9de34b55580f9cb492061acb7698))
* **deps:** bump google.golang.org/grpc ([#37](https://github.com/langchain-ai/langsmith-go/issues/37)) ([bd75dd5](https://github.com/langchain-ai/langsmith-go/commit/bd75dd510aed9e68fbb4cc1ee0d7ca0673a847a1))
* rename langchain_base_url to langsmith_endpoint ([#22](https://github.com/langchain-ai/langsmith-go/issues/22)) ([66b5cb4](https://github.com/langchain-ai/langsmith-go/commit/66b5cb449050d5fff16ed86bad49fe82a99b3eee))
* stable release ([#28](https://github.com/langchain-ai/langsmith-go/issues/28)) ([127e4a7](https://github.com/langchain-ai/langsmith-go/commit/127e4a7027ff8066289a4f0407a07730209e2ee0))
* stable release ([#31](https://github.com/langchain-ai/langsmith-go/issues/31)) ([3e69fc6](https://github.com/langchain-ai/langsmith-go/commit/3e69fc60056c409c53389d5ccb2746a93eaf0107))

## 0.10.0 (2026-05-06)

Full Changelog: [v0.9.1...v0.10.0](https://github.com/langchain-ai/langsmith-go/compare/v0.9.1...v0.10.0)

### Features

* add explicit profile client option ([#82](https://github.com/langchain-ai/langsmith-go/issues/82)) ([75abe5d](https://github.com/langchain-ai/langsmith-go/commit/75abe5d418912d74058a7df7be422914a1d9bdb6))

## 0.9.1 (2026-05-06)

Full Changelog: [v0.9.0...v0.9.1](https://github.com/langchain-ai/langsmith-go/compare/v0.9.0...v0.9.1)

### Features

* **api:** api update ([2491248](https://github.com/langchain-ai/langsmith-go/commit/24912489c843b0fd600c9abab0e3a31d8e0fc561))
* **sandbox:** add Go command runtime helpers ([#79](https://github.com/langchain-ai/langsmith-go/issues/79)) ([e2d8350](https://github.com/langchain-ai/langsmith-go/commit/e2d8350b69cfde81d2f378792f0fcec81a6b5c37))

## 0.9.0 (2026-05-05)

Full Changelog: [v0.8.1...v0.9.0](https://github.com/langchain-ai/langsmith-go/compare/v0.8.1...v0.9.0)

### Features

* **sdk:** add hub directories endpoints to Stainless config ([31b6912](https://github.com/langchain-ai/langsmith-go/commit/31b6912e72e6639278333f651f4b126c6d5b75ba))

## 0.8.1 (2026-05-05)

Full Changelog: [v0.8.0...v0.8.1](https://github.com/langchain-ai/langsmith-go/compare/v0.8.0...v0.8.1)

### Features

* **api:** api update ([4797308](https://github.com/langchain-ai/langsmith-go/commit/4797308a9e8b3d61d88778e62fc99a5727ad36a4))
* **api:** api update ([83870c6](https://github.com/langchain-ai/langsmith-go/commit/83870c621fe79207ae365ad25b591a024a83dbf4))

## 0.8.0 (2026-05-04)

Full Changelog: [v0.7.0...v0.8.0](https://github.com/langchain-ai/langsmith-go/compare/v0.7.0...v0.8.0)

### Features

* **api:** api update ([8bbec4d](https://github.com/langchain-ai/langsmith-go/commit/8bbec4d9272a9435eb7ce2b6413ea6cb762c20f8))
* emit new_token span event on first content delta in streaming wrappers ([#67](https://github.com/langchain-ai/langsmith-go/issues/67)) ([54da463](https://github.com/langchain-ai/langsmith-go/commit/54da46347b7fb28e2c6df6aa535ba6a98790f533))


### Chores

* avoid embedding reflect.Type for dead code elimination ([f6f1dab](https://github.com/langchain-ai/langsmith-go/commit/f6f1dab8bdba8fc6caeef6c4ee2b834e0c7a89d6))

## 0.7.0 (2026-04-30)

Full Changelog: [v0.6.0...v0.7.0](https://github.com/langchain-ai/langsmith-go/compare/v0.6.0...v0.7.0)

### Features

* **api:** add workspaces ([ed50eeb](https://github.com/langchain-ai/langsmith-go/commit/ed50eebd3d9ac08fc1fec472bfb4a5d40a1e590c))
* **api:** api update ([b5910ea](https://github.com/langchain-ai/langsmith-go/commit/b5910eaefeba8720ff240d9178392d5d6773d307))
* **api:** manual updates ([5e08957](https://github.com/langchain-ai/langsmith-go/commit/5e089576d81cde6a023e8700b0b93e86f62cd07c))
* **api:** manual updates ([a1398c9](https://github.com/langchain-ai/langsmith-go/commit/a1398c9a11d955882bf9a10ff8448ab7bb3d163a))

## 0.6.0 (2026-04-29)

Full Changelog: [v0.5.0...v0.6.0](https://github.com/langchain-ai/langsmith-go/compare/v0.5.0...v0.6.0)

### Features

* **api:** api update ([f478bad](https://github.com/langchain-ai/langsmith-go/commit/f478bad4cb70beadb709b5318b9984cd86dd490c))
* **api:** api update ([fa2dbdb](https://github.com/langchain-ai/langsmith-go/commit/fa2dbdb60e9e570876d006655aae7556604ef05b))
* **go:** add default http client with timeout ([14b7982](https://github.com/langchain-ai/langsmith-go/commit/14b7982638dca6d1e8c057176f9a8717e03d25f8))
* load LangSmith profile auth in client ([#53](https://github.com/langchain-ai/langsmith-go/issues/53)) ([f15e14e](https://github.com/langchain-ai/langsmith-go/commit/f15e14e16b5e67a688b900e59ffc3e9f134c0a98))
* support setting headers via env ([cdb1356](https://github.com/langchain-ai/langsmith-go/commit/cdb13565cbe6016081c90e9f1cef88c89036d92e))


### Reverts

* load LangSmith profile auth in client ([#65](https://github.com/langchain-ai/langsmith-go/issues/65)) ([03d2f40](https://github.com/langchain-ai/langsmith-go/commit/03d2f400a3bedca1e131a6197f1e19dfed58eee3))


### Chores

* sync next with main for release ([#64](https://github.com/langchain-ai/langsmith-go/issues/64)) ([1458751](https://github.com/langchain-ai/langsmith-go/commit/14587513b78b4f4c81163b40c1235d8e4662d4bc))

## 0.5.0 (2026-04-23)

Full Changelog: [v0.4.0...v0.5.0](https://github.com/langchain-ai/langsmith-go/compare/v0.4.0...v0.5.0)

### Features

* **api:** api update ([7c5a612](https://github.com/langchain-ai/langsmith-go/commit/7c5a612276aa931b0a238d02f329af40c99fb19e))
* **evaluators:** add list evaluators (GET /api/v1/runs/rules) ([8ddcd54](https://github.com/langchain-ai/langsmith-go/commit/8ddcd545dca0d643137b3f7fc2bd84bf29f9bebe))


### Chores

* **internal:** more robust bootstrap script ([592b556](https://github.com/langchain-ai/langsmith-go/commit/592b5568c42e8b3de6db283e68d64676eac197f3))

## 0.4.0 (2026-04-21)

Full Changelog: [v0.3.0...v0.4.0](https://github.com/langchain-ai/langsmith-go/compare/v0.3.0...v0.4.0)

### Features

* **api:** api update ([0f99b31](https://github.com/langchain-ai/langsmith-go/commit/0f99b3146284bbd2d2963aa5d42510b2c7ce4a43))
* **api:** api update ([cd16ebc](https://github.com/langchain-ai/langsmith-go/commit/cd16ebc19568ca9f3acec14a83cdbf2c6d2a6283))
* **api:** api update ([ce8d1de](https://github.com/langchain-ai/langsmith-go/commit/ce8d1de2b5a1b8854c79edd2aa4e17df382fbe3d))
* **api:** api update ([c8717cc](https://github.com/langchain-ai/langsmith-go/commit/c8717cc4fc0868e1dd0a579ba3139fc6ec3ccbbd))
* **api:** sandbox apis ([4ef1a1e](https://github.com/langchain-ai/langsmith-go/commit/4ef1a1e741fc129d81938e24671a0db45875ca03))


### Chores

* **deps:** bump go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp ([#54](https://github.com/langchain-ai/langsmith-go/issues/54)) ([1d68865](https://github.com/langchain-ai/langsmith-go/commit/1d68865db174a5d058d70ba5b117c7267201eacd))


### Documentation

* improve examples ([38a244e](https://github.com/langchain-ai/langsmith-go/commit/38a244efc1139cdc4fc0909065acb5dd033cf240))

## 0.3.0 (2026-04-08)

Full Changelog: [v0.2.2...v0.3.0](https://github.com/langchain-ai/langsmith-go/compare/v0.2.2...v0.3.0)

### Features

* **api:** api update ([82c4094](https://github.com/langchain-ai/langsmith-go/commit/82c40941f0a12d8045d921bddfb9d05d54890cf4))
* **api:** api update ([453c395](https://github.com/langchain-ai/langsmith-go/commit/453c395d03e396da59ae9803efa6bff04693e470))
* **api:** api update ([8f3f28a](https://github.com/langchain-ai/langsmith-go/commit/8f3f28aedd17122d51cefb60a4643aa400b68872))
* **api:** api update ([02c60c1](https://github.com/langchain-ai/langsmith-go/commit/02c60c10f9c0b5fff61da3e9bd35711fa7767ee9))
* **api:** api update ([010d179](https://github.com/langchain-ai/langsmith-go/commit/010d179061be24f8abde651a84a5e747020a614a))
* **api:** api update ([c21ec37](https://github.com/langchain-ai/langsmith-go/commit/c21ec374d36a7438a5d0deeaf209464d6ef6f1b7))
* **api:** api update ([27b413d](https://github.com/langchain-ai/langsmith-go/commit/27b413de09e71dd13e5082c2e9d0532cbc4d56ba))

## 0.2.2 (2026-03-30)

Full Changelog: [v0.2.1...v0.2.2](https://github.com/langchain-ai/langsmith-go/compare/v0.2.1...v0.2.2)

### Features

* **api:** api update ([4838570](https://github.com/langchain-ai/langsmith-go/commit/483857019c4b3c4111d93b1b5f0044593b25fb82))
* **api:** api update ([bc2f46b](https://github.com/langchain-ai/langsmith-go/commit/bc2f46b211a935791f8502e0b6eaec6efb45093e))
* **api:** api update ([31b4977](https://github.com/langchain-ai/langsmith-go/commit/31b497729cfb81551e7dc903c8dd6fb6dacc61e5))
* **api:** api update ([59aa8e1](https://github.com/langchain-ai/langsmith-go/commit/59aa8e1df6df83d67779335e2881794571472707))
* **api:** manual updates ([9d68d4c](https://github.com/langchain-ai/langsmith-go/commit/9d68d4c762851ef9b42944e6a1dd5a9a5bb902cf))
* **internal:** support comma format in multipart form encoding ([8c561c7](https://github.com/langchain-ai/langsmith-go/commit/8c561c72b74ead65cbe4de6005ad8fd3424592e8))
* multipart ingestion ([#36](https://github.com/langchain-ai/langsmith-go/issues/36)) ([ff6f440](https://github.com/langchain-ai/langsmith-go/commit/ff6f440535e77ebcf805fd5a2fb589df23b135fb))


### Bug Fixes

* prevent duplicate ? in query params ([87a3062](https://github.com/langchain-ai/langsmith-go/commit/87a30622638f311349a19b4fcfa4d1f28476ae63))


### Chores

* add target-branch next for Stainless posture compliance ([#48](https://github.com/langchain-ai/langsmith-go/issues/48)) ([e190929](https://github.com/langchain-ai/langsmith-go/commit/e190929227183902197ae1a20bd267071bd9b26e))
* **ci:** skip lint on metadata-only changes ([9a00886](https://github.com/langchain-ai/langsmith-go/commit/9a00886ca5a171d0e5e8dc43e78672b9643c5a70))
* **ci:** support opting out of skipping builds on metadata-only commits ([d61b04d](https://github.com/langchain-ai/langsmith-go/commit/d61b04dfeb7be85aad1c4acbc09fc2b3250191a0))
* dependabot ([#26](https://github.com/langchain-ai/langsmith-go/issues/26)) ([02b58a3](https://github.com/langchain-ai/langsmith-go/commit/02b58a3fc5f16b551a0ec87b7017b0eb5f282a66))
* **internal:** update gitignore ([701ad97](https://github.com/langchain-ai/langsmith-go/commit/701ad973197958f06c57f0ca4a99f13d357b6a96))
* remove unnecessary error check for url parsing ([3fb1e50](https://github.com/langchain-ai/langsmith-go/commit/3fb1e50adbbda3f8e5bfbdb7ba1da9f198dd77db))

## 0.2.1 (2026-03-20)

Full Changelog: [v0.2.0...v0.2.1](https://github.com/langchain-ai/langsmith-go/compare/v0.2.0...v0.2.1)

### Features

* add insights fetching to go sdk ([#40](https://github.com/langchain-ai/langsmith-go/issues/40)) ([21bbebd](https://github.com/langchain-ai/langsmith-go/commit/21bbebdf871402fb3faf11de658cacc5903dc0d1))
* **api:** manual updates ([174f299](https://github.com/langchain-ai/langsmith-go/commit/174f299ca32d15cda0fe1a1e098afdf7349e1da6))

## 0.2.0 (2026-03-20)

Full Changelog: [v0.1.0...v0.2.0](https://github.com/langchain-ai/langsmith-go/compare/v0.1.0...v0.2.0)

### Features

* added additional unit, integration, and build tests ([#35](https://github.com/langchain-ai/langsmith-go/issues/35)) ([04d6459](https://github.com/langchain-ai/langsmith-go/commit/04d6459c5b3360ba5b480b47942ca0afcc1bd305))
* **api:** api update ([8c6ea84](https://github.com/langchain-ai/langsmith-go/commit/8c6ea84c59f26519de8df7c9f0a49f5010d2ae97))
* **api:** api update ([44b6787](https://github.com/langchain-ai/langsmith-go/commit/44b67875d837ee81272190fa2f6cc3d7d293838d))
* **api:** api update ([f9a6d01](https://github.com/langchain-ai/langsmith-go/commit/f9a6d01eb7117d07b2c389bc5498274c78a8b09c))
* **api:** api update ([21524b5](https://github.com/langchain-ai/langsmith-go/commit/21524b5ba8b7c94eb532de1f49aa285e4fd983de))
* **api:** api update ([b67882f](https://github.com/langchain-ai/langsmith-go/commit/b67882f256ae2a50924554361403a388ba134cc9))
* **api:** api update ([8f5a97b](https://github.com/langchain-ai/langsmith-go/commit/8f5a97b00167f8147040959411fb3e447c7c4b21))
* **api:** api update ([cb7bca2](https://github.com/langchain-ai/langsmith-go/commit/cb7bca2e6e8676b3915e628f57bf05568a1b3e1b))
* **api:** api update ([27c213a](https://github.com/langchain-ai/langsmith-go/commit/27c213a5bb7dac3f4f79a97ffbf6eab70d416074))
* **api:** api update ([76645a9](https://github.com/langchain-ai/langsmith-go/commit/76645a9523c50eb63caf95b1f82a4de9652dac46))
* **api:** api update ([e5b911d](https://github.com/langchain-ai/langsmith-go/commit/e5b911d68676a8d6a45137cb063c05413a225123))
* **api:** api update ([1b97b1f](https://github.com/langchain-ai/langsmith-go/commit/1b97b1f0e2e1b0153eb55c1534a7d722c58b69e7))
* **api:** api update ([84f0890](https://github.com/langchain-ai/langsmith-go/commit/84f0890c7f9ef2f85a1a2f9b609cb8c885132670))
* **api:** api update ([5d441d4](https://github.com/langchain-ai/langsmith-go/commit/5d441d4da2ae3f7d9a69af8104168525606dab75))
* **api:** manual updates ([2c1f662](https://github.com/langchain-ai/langsmith-go/commit/2c1f66280102acb26c02f004ee63ba560bbfe0a5))
* **api:** manual updates ([fc9015e](https://github.com/langchain-ai/langsmith-go/commit/fc9015e9d5267a0a1aa88ce6a313d4125df9b3f0))
* **api:** manual updates ([d8c5c5f](https://github.com/langchain-ai/langsmith-go/commit/d8c5c5f475e879a16eb275b2ba89a1e23a13696f))
* **api:** manual updates ([ee37b62](https://github.com/langchain-ai/langsmith-go/commit/ee37b62b1fa6f54cd0a0f33cda0e70cbe445788c))


### Bug Fixes

* allow canceling a request while it is waiting to retry ([1e74640](https://github.com/langchain-ai/langsmith-go/commit/1e74640a8bf7c5ed31666c737ac2e164c0e8e9d2))
* **internal:** skip tests that depend on mock server ([1a5872b](https://github.com/langchain-ai/langsmith-go/commit/1a5872b68ddb36de94355d0901b1f7ede5e76d56))
* type mismatch ([#39](https://github.com/langchain-ai/langsmith-go/issues/39)) ([bd78bb5](https://github.com/langchain-ai/langsmith-go/commit/bd78bb585c5538b289f00430921489071ce91e08))


### Chores

* change user client ([#38](https://github.com/langchain-ai/langsmith-go/issues/38)) ([76850c7](https://github.com/langchain-ai/langsmith-go/commit/76850c7cfc34065b4a42141e97b794e12e437e6e))
* **ci:** skip uploading artifacts on stainless-internal branches ([061ca81](https://github.com/langchain-ai/langsmith-go/commit/061ca81134fd8a077295a2764e9c902e055d223d))
* **deps:** bump go.opentelemetry.io/otel/sdk ([#33](https://github.com/langchain-ai/langsmith-go/issues/33)) ([675dfba](https://github.com/langchain-ai/langsmith-go/commit/675dfba4834e9de34b55580f9cb492061acb7698))
* **deps:** bump google.golang.org/grpc ([#37](https://github.com/langchain-ai/langsmith-go/issues/37)) ([bd75dd5](https://github.com/langchain-ai/langsmith-go/commit/bd75dd510aed9e68fbb4cc1ee0d7ca0673a847a1))
* **internal:** codegen related update ([8beb884](https://github.com/langchain-ai/langsmith-go/commit/8beb884529d7bc3dde4ed9cbeb670350f46c6832))
* **internal:** codegen related update ([de31cba](https://github.com/langchain-ai/langsmith-go/commit/de31cba21aca4195cdc3be341e4a5882d3d8da53))
* **internal:** minor cleanup ([3bd3438](https://github.com/langchain-ai/langsmith-go/commit/3bd3438e0341b55894667b2979b9e80c1ee788f9))
* **internal:** move custom custom `json` tags to `api` ([dac02d6](https://github.com/langchain-ai/langsmith-go/commit/dac02d65bd10b3c3b0978ef881cf78cb7c1f49c1))
* **internal:** remove mock server code ([29de91e](https://github.com/langchain-ai/langsmith-go/commit/29de91e1d14eb45ec8149e451f6b3909cbecb9f9))
* **internal:** tweak CI branches ([bb0d1e5](https://github.com/langchain-ai/langsmith-go/commit/bb0d1e50b42591f400aad576ae04d030a723229d))
* **internal:** use explicit returns ([a45d5f9](https://github.com/langchain-ai/langsmith-go/commit/a45d5f9d16e30714eea65fa1c853202f0b509ffc))
* **internal:** use explicit returns in more places ([49ac557](https://github.com/langchain-ai/langsmith-go/commit/49ac557268964fee91b086ca93d26941bcd4bdcd))
* update mock server docs ([08bd0c3](https://github.com/langchain-ai/langsmith-go/commit/08bd0c3bbe4a380ef361cbedcef438996806a78b))
* update placeholder string ([5165a27](https://github.com/langchain-ai/langsmith-go/commit/5165a27b225207cbfd3c9f1aed806a4e30e0db5d))

## 0.1.0 (2026-02-19)

Full Changelog: [v0.1.0-alpha.10...v0.1.0](https://github.com/langchain-ai/langsmith-go/compare/v0.1.0-alpha.10...v0.1.0)

### Chores

* stable release ([#28](https://github.com/langchain-ai/langsmith-go/issues/28)) ([127e4a7](https://github.com/langchain-ai/langsmith-go/commit/127e4a7027ff8066289a4f0407a07730209e2ee0))
* stable release ([#31](https://github.com/langchain-ai/langsmith-go/issues/31)) ([3e69fc6](https://github.com/langchain-ai/langsmith-go/commit/3e69fc60056c409c53389d5ccb2746a93eaf0107))

## 0.1.0-alpha.10 (2026-02-19)

Full Changelog: [v0.1.0-alpha.9...v0.1.0-alpha.10](https://github.com/langchain-ai/langsmith-go/compare/v0.1.0-alpha.9...v0.1.0-alpha.10)

### Features

* **api:** api update ([fafcd6d](https://github.com/langchain-ai/langsmith-go/commit/fafcd6dac4bb2999e9caf0ecd48e160814d4f20a))
* **api:** api update ([a37c8c2](https://github.com/langchain-ai/langsmith-go/commit/a37c8c2dc4938ea718370bd1a1cfc83e63ffd852))
* **api:** api update ([e892367](https://github.com/langchain-ai/langsmith-go/commit/e89236788b500e796c37d6f19150acc0e96444af))
* **api:** api update ([b0f5add](https://github.com/langchain-ai/langsmith-go/commit/b0f5addf212f54d27f50700b8938317e04477030))
* **api:** api update ([3baff5d](https://github.com/langchain-ai/langsmith-go/commit/3baff5dcc7247fd4191e91715aab109c0d644536))
* **api:** api update ([4bb8835](https://github.com/langchain-ai/langsmith-go/commit/4bb88355dc1215542f0afdfd21919f38c3b81b52))
* **api:** api update ([79854d5](https://github.com/langchain-ai/langsmith-go/commit/79854d5907831d0ccbfd611062ccf03d0baf22ed))
* **api:** api update ([488b81d](https://github.com/langchain-ai/langsmith-go/commit/488b81d21399c46ab5338c7e23552e3e790564a3))
* **api:** api update ([735e948](https://github.com/langchain-ai/langsmith-go/commit/735e9482c7cfdb19554688a08a94055572d104e1))


### Bug Fixes

* **client:** use correct format specifier for header serialization ([7f9dfea](https://github.com/langchain-ai/langsmith-go/commit/7f9dfeafa7d1272a77b681c6d04f4e802577ac94))


### Chores

* **api:** minor updates ([d251895](https://github.com/langchain-ai/langsmith-go/commit/d2518950220c7132bfeabd5fe37db49d4f2ae34f))

## 0.1.0-alpha.9 (2026-01-27)

Full Changelog: [v0.1.0-alpha.8...v0.1.0-alpha.9](https://github.com/langchain-ai/langsmith-go/compare/v0.1.0-alpha.8...v0.1.0-alpha.9)

### Features

* **api:** api update ([3a33ebc](https://github.com/langchain-ai/langsmith-go/commit/3a33ebce78a90e57932eb790087e81f9bb85dbbe))
* **api:** api update ([276df7b](https://github.com/langchain-ai/langsmith-go/commit/276df7b1a02c02699b3e846896ac02fe3c9ea1ed))
* **api:** manual updates ([759e660](https://github.com/langchain-ai/langsmith-go/commit/759e6604655570b6387f89ab01d3a70496b95116))
* **api:** manual updates ([fb96e0d](https://github.com/langchain-ai/langsmith-go/commit/fb96e0daa29ceced88eff17b6bcce8a2a1b55966))

## 0.1.0-alpha.8 (2026-01-23)

Full Changelog: [v0.1.0-alpha.7...v0.1.0-alpha.8](https://github.com/langchain-ai/langsmith-go/compare/v0.1.0-alpha.7...v0.1.0-alpha.8)

### Features

* **api:** api update ([086dbef](https://github.com/langchain-ai/langsmith-go/commit/086dbefc54d0aa66112df736ffa9931db9023475))
* **api:** manual updates ([6df9292](https://github.com/langchain-ai/langsmith-go/commit/6df92927c7dc7072023b115552942b8641b94b65))
* **api:** manual updates ([7146ed4](https://github.com/langchain-ai/langsmith-go/commit/7146ed43004342d207bbd6250349ae2f77f62f5d))
* **api:** manual updates ([531ec16](https://github.com/langchain-ai/langsmith-go/commit/531ec16a61dba409170587de365832a09e3326c6))


### Chores

* rename langchain_base_url to langsmith_endpoint ([#22](https://github.com/langchain-ai/langsmith-go/issues/22)) ([66b5cb4](https://github.com/langchain-ai/langsmith-go/commit/66b5cb449050d5fff16ed86bad49fe82a99b3eee))

## 0.1.0-alpha.7 (2026-01-22)

Full Changelog: [v0.1.0-alpha.6...v0.1.0-alpha.7](https://github.com/langchain-ai/langsmith-go/compare/v0.1.0-alpha.6...v0.1.0-alpha.7)

### Features

* added high level tracer initialization ([#21](https://github.com/langchain-ai/langsmith-go/issues/21)) ([031e9e8](https://github.com/langchain-ai/langsmith-go/commit/031e9e89a644ca7e5ca518e3c8bbec50461e0585))
* **api:** api update ([146db7b](https://github.com/langchain-ai/langsmith-go/commit/146db7b1b43663bc4d064aa8b40c4faff8339942))


### Bug Fixes

* **docs:** add missing pointer prefix to api.md return types ([0d8ba3a](https://github.com/langchain-ai/langsmith-go/commit/0d8ba3ae02d75b410a89cee54d07f7e7b73ba7ea))


### Chores

* **internal:** update `actions/checkout` version ([faac99e](https://github.com/langchain-ai/langsmith-go/commit/faac99e1ba11d1b495e077bfcc84f7b3336e280c))

## 0.1.0-alpha.6 (2026-01-15)

Full Changelog: [v0.1.0-alpha.5...v0.1.0-alpha.6](https://github.com/langchain-ai/langsmith-go/compare/v0.1.0-alpha.5...v0.1.0-alpha.6)

### Features

* **api:** api update ([402c765](https://github.com/langchain-ai/langsmith-go/commit/402c7650086efacfee5d42d11bf5672745da8f55))


### Bug Fixes

* added fix for missing thread token counts ([#19](https://github.com/langchain-ai/langsmith-go/issues/19)) ([6c54b0f](https://github.com/langchain-ai/langsmith-go/commit/6c54b0fbac81a2df9b0de9d38f3e3fd54180637d))

## 0.1.0-alpha.5 (2026-01-14)

Full Changelog: [v0.1.0-alpha.4...v0.1.0-alpha.5](https://github.com/langchain-ai/langsmith-go/compare/v0.1.0-alpha.4...v0.1.0-alpha.5)

### Features

* **api:** api update ([925146c](https://github.com/langchain-ai/langsmith-go/commit/925146c93683a7b98324d8b1b2bf27b3d4deec8d))
* **api:** api update ([40886b9](https://github.com/langchain-ai/langsmith-go/commit/40886b91e1471e64dff8dfb274b8bfe179ac99f9))
* **api:** api update ([74c71ed](https://github.com/langchain-ai/langsmith-go/commit/74c71eda0feb1f9a5885404d8583671e34585fb1))
* **api:** api update ([9dad560](https://github.com/langchain-ai/langsmith-go/commit/9dad56055048b0a1376c45d125de51a9da8f7446))
* **api:** api update ([df983a3](https://github.com/langchain-ai/langsmith-go/commit/df983a31e6f0ded956237952f91aade41bed48aa))
* **api:** api update ([13e585b](https://github.com/langchain-ai/langsmith-go/commit/13e585bda50d281da4a45d9968acdf37567555cf))
* **api:** api update ([e7ba714](https://github.com/langchain-ai/langsmith-go/commit/e7ba714691bc74fb530a729ece4f1bf63159d2a4))
* **api:** api update ([64f64ed](https://github.com/langchain-ai/langsmith-go/commit/64f64ed425d061c542cdc767c2991c3065b28f30))
* **api:** manual updates ([13e2d39](https://github.com/langchain-ai/langsmith-go/commit/13e2d39dd5518d343d1dbd1fd5ef07744f9e0c9a))


### Bug Fixes

* skip usage tests that don't work with Prism ([6f397c4](https://github.com/langchain-ai/langsmith-go/commit/6f397c4441cd81e2d6ff8e85953502e1e39a8afb))


### Chores

* **internal:** codegen related update ([cbcbc79](https://github.com/langchain-ai/langsmith-go/commit/cbcbc790d92feb7a25fce8dcccdf363504e76a96))

## 0.1.0-alpha.4 (2025-12-10)

Full Changelog: [v0.1.0-alpha.3...v0.1.0-alpha.4](https://github.com/langchain-ai/langsmith-go/compare/v0.1.0-alpha.3...v0.1.0-alpha.4)

### Features

* added tracing with go openai client ([#16](https://github.com/langchain-ai/langsmith-go/issues/16)) ([49d5dce](https://github.com/langchain-ai/langsmith-go/commit/49d5dce40aced07d8fef90dd4bcc5eb6391221fc))
* **api:** api update ([5a2210d](https://github.com/langchain-ai/langsmith-go/commit/5a2210dafdd9faa25832178a5edc92d92b9dac58))

## 0.1.0-alpha.3 (2025-12-09)

Full Changelog: [v0.1.0-alpha.2...v0.1.0-alpha.3](https://github.com/langchain-ai/langsmith-go/compare/v0.1.0-alpha.2...v0.1.0-alpha.3)

### Features

* **api:** api update ([3b81dd1](https://github.com/langchain-ai/langsmith-go/commit/3b81dd1e9e37c6d7c3932dce8ce8730fcd9b7515))
* go-openai and anthropic tracing examples ([#14](https://github.com/langchain-ai/langsmith-go/issues/14)) ([cdddc56](https://github.com/langchain-ai/langsmith-go/commit/cdddc56d3d9c6bfa7a7be385757a2b05b9ebe139))

## 0.1.0-alpha.2 (2025-12-09)

Full Changelog: [v0.1.0-alpha.1...v0.1.0-alpha.2](https://github.com/langchain-ai/langsmith-go/compare/v0.1.0-alpha.1...v0.1.0-alpha.2)

### Features

* **api:** api update ([9961cd7](https://github.com/langchain-ai/langsmith-go/commit/9961cd783e6a42711329554a16ffe8a4ecdbe175))
* **api:** manual updates ([5b09d69](https://github.com/langchain-ai/langsmith-go/commit/5b09d69af8b36c0b824ca47c9c7b48ef7f9e9339))


### Chores

* **api:** delete index methods ([a9333cc](https://github.com/langchain-ai/langsmith-go/commit/a9333cc11eed5b3061e21317e5f0b2ee06b08041))

## 0.1.0-alpha.1 (2025-12-09)

Full Changelog: [v0.0.1...v0.1.0-alpha.1](https://github.com/langchain-ai/langsmith-go/compare/v0.0.1...v0.1.0-alpha.1)

### Features

* add prompt example ([#2](https://github.com/langchain-ai/langsmith-go/issues/2)) ([f9d7cea](https://github.com/langchain-ai/langsmith-go/commit/f9d7ceaedff9477b12b95e768352fdf2e400a132))
* add record experiment example ([#3](https://github.com/langchain-ai/langsmith-go/issues/3)) ([36834e3](https://github.com/langchain-ai/langsmith-go/commit/36834e34da8a91ff1e03e2c7397b2c277e26bd2e))
* added dataset example ([#7](https://github.com/langchain-ai/langsmith-go/issues/7)) ([a575630](https://github.com/langchain-ai/langsmith-go/commit/a57563027011e78d36f484e4f1c0dafa18d2fc5c))
* added evaluation example ([#8](https://github.com/langchain-ai/langsmith-go/issues/8)) ([df85f8f](https://github.com/langchain-ai/langsmith-go/commit/df85f8f0ea904aa0152f67af33915ae9dfcb6c14))
* added otel ingestion examples ([de957e9](https://github.com/langchain-ai/langsmith-go/commit/de957e93220576ce553ace2b2de0bc5d308e1108))
* **api:** add go target ([07c2406](https://github.com/langchain-ai/langsmith-go/commit/07c240666a7c39e1d684090b20286dd3e5dae6ec))
* **api:** api update ([720fae2](https://github.com/langchain-ai/langsmith-go/commit/720fae2738cf1101e291dd1caf849bda2030379b))
* **api:** api update ([f55b0d3](https://github.com/langchain-ai/langsmith-go/commit/f55b0d30a81c1b0b9728b00c30875452de31e8aa))
* **api:** api update ([afc0dd8](https://github.com/langchain-ai/langsmith-go/commit/afc0dd80d6a758e51ada8b308d6fc65bf9fc4d6b))
* **api:** api update ([92faff9](https://github.com/langchain-ai/langsmith-go/commit/92faff9c16d4f7a1026d9dd9c1a85fe37afa2284))
* **api:** api update ([4620906](https://github.com/langchain-ai/langsmith-go/commit/4620906243fa4a98071c89dcef2e815b13e5e626))
* **api:** api update ([5800689](https://github.com/langchain-ai/langsmith-go/commit/5800689a7207e62f058ec2ba8062f4d955496855))
* **api:** manual updates ([e360eb9](https://github.com/langchain-ai/langsmith-go/commit/e360eb9ad3f42612329f3b5e5ad397317a1f4b0a))
* **api:** pagination read me ([1f39895](https://github.com/langchain-ai/langsmith-go/commit/1f398959ad0828412ff7a25cca1511f18899a714))
* **api:** readme example - change REPLACE_ME session_id to uuid ([b4014e5](https://github.com/langchain-ai/langsmith-go/commit/b4014e5653f306ab5da7221d0ac482e8cbd08911))
* list runs example ([218ea3b](https://github.com/langchain-ai/langsmith-go/commit/218ea3b5914409190927e130699e0d2ea9c4ffc9))


### Bug Fixes

* **mcp:** correct code tool API endpoint ([2088a47](https://github.com/langchain-ai/langsmith-go/commit/2088a47e50a2dabf924637810e0d1ff53a29b096))
* prompt example dotted order formatting ([#10](https://github.com/langchain-ai/langsmith-go/issues/10)) ([8961794](https://github.com/langchain-ai/langsmith-go/commit/8961794aaf7f488031ec95581e403101ba742e70))
* rename param to avoid collision ([0b45bf0](https://github.com/langchain-ai/langsmith-go/commit/0b45bf08560d5661d52377a622d873f393865f05))


### Chores

* elide duplicate aliases ([4bd5c33](https://github.com/langchain-ai/langsmith-go/commit/4bd5c33d7ee3f8b17439449b5fadf510f949181b))
* **internal:** codegen related update ([d98b055](https://github.com/langchain-ai/langsmith-go/commit/d98b0552999fd1315767a9d0a1232a40d066d5c3))
* update SDK settings ([d6cb6f1](https://github.com/langchain-ai/langsmith-go/commit/d6cb6f18a01dedce7b1ec43c3ab59a8cf1915ade))


### Documentation

* Add configuration to README ([#5](https://github.com/langchain-ai/langsmith-go/issues/5)) ([59244be](https://github.com/langchain-ai/langsmith-go/commit/59244bec89a9804cfac62f1e7a550b6f5fa48329))
* add exmaple section to README ([#9](https://github.com/langchain-ai/langsmith-go/issues/9)) ([70046c7](https://github.com/langchain-ai/langsmith-go/commit/70046c7b0f6a6cdf115a9d6adf28ee62920868c7))
