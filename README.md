<p align="center">
    <img src="./docs/public/images/logo.png" width="280" alt="Flagr">
</p>

<p align="center">
    <a href="https://github.com/openflagr/flagr/actions/workflows/ci.yml?query=branch%3Amain+" target="_blank">
        <img src="https://github.com/openflagr/flagr/actions/workflows/ci.yml/badge.svg?branch=main" alt="CI status">
    </a>
    <a href="https://goreportcard.com/report/github.com/openflagr/flagr" target="_blank">
        <img src="https://goreportcard.com/badge/github.com/openflagr/flagr" alt="Go Report Card">
    </a>
    <a href="https://pkg.go.dev/github.com/openflagr/flagr" target="_blank">
        <img src="https://img.shields.io/badge/pkg.go.dev-reference-green.svg" alt="Go Reference">
    </a>
    <a href="https://github.com/openflagr/flagr/releases" target="_blank">
        <img src="https://img.shields.io/github/release/openflagr/flagr.svg?style=flat&color=green" alt="Latest release">
    </a>
    <a href="https://codecov.io/gh/openflagr/flagr">
        <img src="https://codecov.io/gh/openflagr/flagr/branch/main/graph/badge.svg?token=iwjv26grrN" alt="Code coverage">
    </a>
    <a href="https://deepwiki.com/openflagr/flagr">
        <img src="https://img.shields.io/badge/Ask-DeepWiki-blue.svg" alt="Ask DeepWiki">
    </a>
</p>

<h3 align="center">
    <a href="https://try-flagr.onrender.com">▶ Try the live demo</a>
    &nbsp;&nbsp;•&nbsp;&nbsp;
    <a href="https://openflagr.github.io/flagr/">📖 Read the documentation</a>
</h3>

<p align="center">
    <sub>The demo needs no installation. It can take some seconds to start.</sub>
</p>

## What is Flagr?

Flagr is an open-source service for feature flags. A feature flag lets you change your app without a new deployment.

Use Flagr to:

- **Control features.** Set a feature to on or off.
- **Release in steps.** Give a feature to a small group first. Then increase the group.
- **Do A/B tests.** Show different versions to different users, and record the results.
- **Change settings.** Send new values, such as a color or a limit, to your app.

## How it works

You deploy Flagr in your company network. Your teams use it as an internal tool, and your apps use it as a service.

<p align="center">
    <img src="./docs/public/images/how_flagr_works.svg" width="900" alt="1. You deploy Flagr and its database in your company network. 2. Your teams and AI agents set the rules. 3. Your apps send a user to Flagr. 4. Flagr returns a variant. 5. Optionally, Flagr records the results in your data tools.">
</p>

**Flagr is fast.** It answers from memory and does not read the database for each request. In our [load test](./benchmark) at 2,000 requests per second, half of the answers took less than 0.4 ms, and 99% took less than 1.5 ms.

## Core concepts

You control each feature with one **flag**. A flag contains variants and segments:

| Concept | What it is | Example |
| ------- | ---------- | ------- |
| **Flag** | A feature that you control. You can set it to on or off. | `button-color` |
| **Variant** | A version of the feature. | `green`, `blue` |
| **Attachment** | Optional settings that a variant sends to your app. | `{ "color": "#0d7d5a" }` |
| **Segment** | A group of users. | Users in New York |
| **Constraint** | A condition that puts a user in a segment. | `state == "NY"` |
| **Rollout** | The percentage of the segment that gets a variant. | 80% |
| **Distribution** | How Flagr divides those users between the variants. | 50% `green`, 50% `blue` |
| **Entity** | The user, device, or other item that your app asks about. | User `127` |

An **evaluation** is one question from your app: which variant does this entity get? This example shows how Flagr finds the answer:

<p align="center">
    <img src="./docs/public/images/how_flagr_selects.svg" width="900" alt="Flagr makes sure that the flag is on, and then examines the segments in sequence. If the constraint does not match, Flagr goes to the next segment. If it matches, the rollout and the distribution of that segment select the result. User 127 in New York matches segment 1 and gets green.">
</p>

Three rules are important:

- **The first match wins.** Flagr examines the segments in sequence and stops at the first segment that contains the entity. If the entity is not in the rollout of that segment, Flagr does not try the next one.
- **The answer is stable.** An entity gets the same variant each time if its ID and the rules do not change.
- **No variant is a normal answer.** Your app must always have a default.

For more details, read the [overview](https://openflagr.github.io/flagr/flagr_overview).

## Quick start

1. Start Flagr with Docker:

   ```sh
   docker run --rm -p 127.0.0.1:18000:18000 ghcr.io/openflagr/flagr
   ```

2. Open <http://localhost:18000> in your browser.
3. Make a flag with the key `button-color`. Add the variants and segments in this picture. In the attachment of `green`, put `{ "color": "#0d7d5a" }`. Then set the flag to on:

   <img src="./docs/public/images/demo_readme.png" width="700" alt="The Flagr web UI shows the button-color flag with two variants and two segments">

4. Ask Flagr for a variant:

   ```sh
   curl -X POST http://localhost:18000/api/v1/evaluation \
     -H 'content-type: application/json' \
     -d '{
       "flagKey": "button-color",
       "entityID": "127",
       "entityContext": { "state": "NY" }
     }'
   ```

   The response contains `green` or `blue`, because each variant has 50% of the users in New York. For example:

   ```json
   {
     "variantKey": "green",
     "variantAttachment": { "color": "#0d7d5a" }
   }
   ```

   This example shows only the important fields. If there is no `variantKey`, use the default.

To connect your app, read the [integration guide](https://openflagr.github.io/flagr/integration) or use a client library: [Go](https://github.com/openflagr/goflagr), [JavaScript](https://github.com/openflagr/jsflagr), [Python](https://github.com/openflagr/pyflagr), or [Ruby](https://github.com/openflagr/rbflagr).

## Deploy for your company

The quick start is for a test only, because Docker deletes the flags when the container stops. For production, make these three decisions:

1. **Where to keep the flags.** Use a [database](https://openflagr.github.io/flagr/flagr_self_host#database-setup), or a [JSON file in Git](https://openflagr.github.io/flagr/flagr_json_flag_spec).
2. **How people sign in.** Authentication is off by default. [Enable it](https://openflagr.github.io/flagr/flagr_env#authentication) before you give access to your teams.
3. **How to protect the admin part.** Your apps need only evaluation. Your teams need the web UI and the admin API. Select one of these options:

<p align="center">
    <img src="./docs/public/images/deployment_options.svg" width="900" alt="Option 1: one Flagr server with authentication. Option 2: a public proxy and a private proxy in front of full Flagr servers. Option 3: a public proxy in front of an evaluation-only server, and a private proxy in front of the admin server.">
</p>

- **Option 1: Authentication only.** The simplest setup. It is a good fit for a private network or bare metal.
- **Option 2: Two proxies, full servers.** The public proxy allows only evaluation. It is a good fit when apps on the internet use Flagr.
- **Option 3: Two proxies, two servers.** The public server is read-only and has no database access. It has the strongest separation, but more parts to operate.

For the steps, read [Self-hosting](https://openflagr.github.io/flagr/flagr_self_host). For a comparison of the options, read [Public access](https://openflagr.github.io/flagr/flagr_self_host#public-access).

## Use an AI agent

An AI agent can deploy and maintain Flagr for you. Give this prompt to your agent:

```text
Read https://openflagr.github.io/flagr/llms.txt and the Agent guide that it links to.
Deploy Flagr for my company, with authentication on.
Ask me which database and which public access option to use, and explain the differences.
Verify the server, and tell me how to open the web UI.
Ask me before you change or delete anything in production.
```

- [Agent guide](https://openflagr.github.io/flagr/flagr_agents): safety rules and commands to deploy, verify, back up, upgrade, and repair Flagr.
- [llms.txt](https://openflagr.github.io/flagr/llms.txt): a short index of the documentation for agents.
- [AGENTS.md](./AGENTS.md): instructions for agents that change the Flagr source code.

## Learn more

- [Use cases](https://openflagr.github.io/flagr/flagr_use_cases): examples of feature flags, A/B tests, and settings.
- [API reference](https://openflagr.github.io/flagr/api_docs/): all API endpoints.

## Contribute

Read the [contribution guide](https://openflagr.github.io/flagr/CONTRIBUTING) before you open a pull request.

## License

Flagr has the [Apache 2.0 license](./LICENSE). This project continues the work of [`checkr/flagr`](https://github.com/checkr/flagr).
