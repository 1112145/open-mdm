# AI assistants

open-mdm is a remote server for the [Model Context Protocol](https://modelcontextprotocol.io)
(MCP), by which AI assistants use other systems. People connect their own
Claude, ChatGPT or Gemini and then ask, for example, "Which systems know the
customer with the phone number 090 123 4567?" or "Explain the ten pairs that are
most likely duplicates."

In this guide, `https://mdm.example.com` stands for the address of your
open-mdm. People find the real one, ready to copy, on the page **AI assistants**.
The names of buttons are those of the vendors in December 2026. They change now
and then.

## What an assistant can do

The assistant works with the account of the person who connected it. It sees what
this person may see, and nothing else.

| Role | What the assistant can do |
| --- | --- |
| Viewer | Search and read golden records with their sources, history and changes, possible duplicates, match quality, domains and reference data, and explain how to [connect another system](#connect-another-system) |
| Steward | Also see loads and the rows they refused |
| Steward, if they allow changes | Also decide on duplicates, split records, correct golden values and map codes |
| Steward, if they allow integrations | Also check and load records, and add code lists |
| Administrator | Also read the audit log |
| Administrator, if they allow integrations | Also create and change domains, delete source records, and manage API keys and webhooks |

No assistant can export or erase records, label pairs for the quality report, or
manage people.

Decisions of an assistant count like those of the person. The history of the
record names both, for example "lan@example.com (through Claude)", and a wrong
merge can be split again.

## Turn it on

It is off until an administrator turns it on. Assistants work for a person, so
[sign-in](deployment.md#sign-in) has to be set up first.

1. Read [Security and privacy](#security-and-privacy). Personal data leaves your server.
2. Open **Admin** and find **AI assistants**.
3. Tick the assistants that people may connect.
   - **Claude**, **ChatGPT** and **Gemini** are the services of Anthropic, OpenAI and Google.
   - **App on a computer** is for programs such as Claude Code and Gemini CLI. open-mdm cannot tell these programs apart, so tick it only if people need it.
4. Decide about **Let assistants make changes**. With it, stewards can let an assistant decide on duplicates and correct records.
5. Decide about **Let assistants set up integrations**. It is for the time in which you [connect another system](#connect-another-system). Without these two, assistants only read. With them, each person decides again when they connect.
6. Press **Save**. The address for assistants appears below, such as `https://mdm.example.com/mcp`.

### What the server needs

- **A public address with HTTPS on port 443**, with a certificate from a public authority and its full chain. Claude, ChatGPT and Gemini connect from the servers of their companies, so an address that works only inside your network is not enough.
- **`MDM_PUBLIC_URL`** has to be exactly the address that people use. Assistants refuse a site whose answers name another address.
- **A proxy that passes on the `Host` and `Authorization` headers.** The paths are `/mcp`, `/oauth/` and `/.well-known/`.
- **No bot protection in front of these paths.** Services such as Cloudflare can take the servers of an assistant for bots and answer with a page to solve a puzzle. Add an exception for these paths, or for the addresses of the vendors: [Anthropic](https://platform.claude.com/docs/en/api/ip-addresses), [OpenAI](https://developers.openai.com/api/docs/guides/ip-addresses), and for Google `108.177.64.0/20`, `142.250.88.0/22`, `172.217.80.0/20`, `192.178.20.0/22`, `192.179.0.0/20`, `74.125.232.0/24` and `136.121.40.0/21`.

Check it from a computer outside your network:

```sh
curl -i -X POST https://mdm.example.com/mcp
```

The answer has to start with `401` and contain a line like this one:

```
WWW-Authenticate: Bearer resource_metadata="https://mdm.example.com/.well-known/oauth-protected-resource/mcp", scope="mdm.read"
```

A `404` with "AI assistants are turned off here" means that no assistant is
turned on. A page in HTML comes from the proxy, not from open-mdm.

## Claude

This works with the Free, Pro, Max, Team and Enterprise plans. The Free plan
allows one connector of your own. Once connected in the browser, it also works in
the Claude apps for computers and phones.

### For yourself (Free, Pro and Max)

1. Open [claude.ai/customize/connectors](https://claude.ai/customize/connectors), select **Add**, then **Add custom connector**.
2. Enter a name, such as `Open MDM`, and the address `https://mdm.example.com/mcp`. Select **Continue**.
3. Keep the options marked **Detected** and select **Add**.
4. Select **Connect**. open-mdm opens. Sign in, check what Claude may do and press **Allow**.
5. In a chat, select **+**, then **Connectors**, and turn on Open MDM.

The button **Add to Claude** on the page **AI assistants** opens step 2 with the
name and address filled in. You can also send people this link. The address in it
has to be encoded:

```
https://claude.ai/customize/connectors?modal=add-custom-connector&connectorName=Open%20MDM&connectorUrl=https%3A%2F%2Fmdm.example.com%2Fmcp
```

### For an organization (Team and Enterprise)

1. An owner opens [Organization settings → Connectors](https://claude.ai/admin-settings/connectors), selects **Add**, then the option for a custom connector and **Web**, and enters the address. After **Continue**, they select **Add**.
2. Each member opens [Customize → Connectors](https://claude.ai/customize/connectors/yours), finds Open MDM and selects **Connect**. Everyone signs in with their own account.

### Claude Code

An administrator has to allow **App on a computer**.

```sh
claude mcp add --transport http open-mdm https://mdm.example.com/mcp
```

Start `claude`, enter `/mcp`, choose `open-mdm` and sign in.

## ChatGPT

Whether you can add your own server depends on your plan, and in a workspace also
on its administrators.

### For yourself

1. Open [chatgpt.com/plugins](https://chatgpt.com/plugins) in the browser, select the plus button, then **Add custom MCP server**.
2. Enter a name, such as `Open MDM`, and a description. Under **Connection**, choose **Server URL** and enter `https://mdm.example.com/mcp`.
3. Choose **OAuth** for the authentication.
4. Select **I understand and want to continue**, then **Create as a plugin**.
5. Install the plugin. open-mdm opens. Sign in, check what ChatGPT may do and press **Allow**.
6. In a chat, type `@`, choose Open MDM and ask your question.

ChatGPT asks for your confirmation before it changes anything. The tools `search`
and `fetch` have the form that ChatGPT needs for deep research, so golden records
can be a source there.

### For a workspace

An administrator opens the admin console and selects **Plugins → Add → Create MCP
plugin**. The values are the same. Everyone signs in with their own account the
first time they use it.

After an update of open-mdm, or after a change of its settings, open the plugin
and select **Refresh**. ChatGPT remembers the list of tools until then.

## Gemini

### The Gemini app

Google [offers this](https://support.google.com/gemini/answer/17209137) for
personal accounts of people who are 18 or older, not for accounts of a company or
school. According to Google it is available in the United States and in English.
Some accounts elsewhere have it too. If you do not find **+ Custom**, your account
does not have it yet.

1. Open [gemini.google.com](https://gemini.google.com) in the browser on a computer.
2. Select **Customize**, then **Connectors** and **+ Custom**. In the older layout, open **Settings → Connected Apps** and select **Add a custom app**.
3. Enter `https://mdm.example.com/mcp` as the **MCP Server URL**. Leave the additional settings closed. Select **Next** and accept the notice.
4. Select **Connect**. open-mdm opens. Sign in, check what Gemini may do and press **Allow**. Do this within 15 minutes, or Gemini reports that the session has expired.
5. Go back to the page of Gemini and select **Connect** again. Gemini does not save the connection without this step.
6. In a chat, type `@`, choose Open MDM and ask your question.

To remove it, open **More details** there and select **Disconnect**, or use
[your Google account](https://myaccount.google.com/linkedapps). To see what Gemini
sends and receives, use its [developer mode](https://gemini.google.com/devmode).
After an update of open-mdm, select **Sync schema** there.

### Gemini Enterprise

Google needs a client ID and a secret for this product.

1. In open-mdm, an administrator opens **Admin** and **AI assistants**. Under **Other apps**, they enter the name `Gemini Enterprise` and the redirect URI `https://vertexaisearch.cloud.google.com/oauth-redirect`, and press **Add app**.
2. Keep the page open. It shows the secret only once.
3. In the Google Cloud console, open **Gemini Enterprise → Apps**, choose the app, then **Connected Data Stores → New data store** and **Custom MCP Server**. Your organization has to allow this kind of data store, and you need the role Discovery Engine Editor.
4. Select **Add MCP server** and copy the values:

   | Field at Google | Value |
   | --- | --- |
   | MCP Server URL | `https://mdm.example.com/mcp` |
   | Authorization URL | `https://mdm.example.com/oauth/authorize` |
   | Token URL | `https://mdm.example.com/oauth/token` |
   | Client ID and Client Secret | As shown by open-mdm |
   | Scopes | `mdm.read`, and `mdm.write` and `mdm.setup` if you allow them |
   | Enable PKCE Support | On |

5. Select **Verify Auth**, sign in to open-mdm and press **Allow**. Then select **Continue**, enter a location and a name, and select **Create**.
6. When the data store is active, open **Actions**, select **Reload custom actions**, choose the ones that people may use and select **Enable actions**. They are off at first.

Google describes these steps in [Set up a custom MCP server](https://docs.cloud.google.com/gemini/enterprise/docs/connectors/custom-mcp-server/set-up-custom-mcp-server).
In the Business edition, an administrator enters the same values under
**Settings & help → Manage team → Connected apps → Add MCP Server**
([Google's guide](https://support.google.com/g/answer/17106276)).

### Gemini CLI and Antigravity

For Gemini CLI, an administrator has to allow **App on a computer**. Then run

```sh
gemini mcp add --transport http open-mdm https://mdm.example.com/mcp
```

and enter `/mcp auth open-mdm` in Gemini CLI.

Antigravity counts as **Gemini** in the settings. In the app, open **Plugins →
Installed → MCP Servers**, select **+**, then **+ Custom**, enter the address and
select **Authenticate**. In a terminal, use
`agy mcp add open-mdm https://mdm.example.com/mcp`, then `/mcp` in the program.

## Other apps

Any app that supports remote MCP servers with OAuth can be connected.

- **An app that runs on the person's computer**, such as an editor, needs only the address. An administrator has to allow **App on a computer**.
- **An app on the internet** has to be added on the **Admin** page, under **AI assistants** and **Other apps**, with its redirect URI, which its documentation names. Enter the client ID and the secret in the app.

Developers can look at the server with the
[MCP Inspector](https://github.com/modelcontextprotocol/inspector). It counts as
an app on a computer:

```sh
npx @modelcontextprotocol/inspector
```

Select **Add Servers → Add manually**, choose the transport **Streamable HTTP**,
enter the address and turn on the connection.

## Connect another system

An assistant can do most of the work of connecting a CRM, a shop or an ERP
system. It reads your domain and the [integration guide](integration.md), tries
the records and creates the access. An assistant that writes code, such as Claude
Code, can then write the program that sends the records.

1. On the **Admin** page, an administrator ticks **Let assistants set up integrations** and saves.
2. Connect the assistant, or disconnect it and connect it again. On the page that asks for your permission, tick **Let it set up integrations too**.
3. Describe the system: "Our CRM should send its customers to Open MDM. Here are three of its records. Check how they fit."
4. Look at what the check says. Nothing is stored yet. If a value is refused or an attribute is missing, decide whether to change the record or the domain.
5. Let the assistant create what is needed, for example a key that may only send records of the source `crm`, or a webhook for changes.
6. After the first records have arrived, ask "Which systems have sent records, and were values refused?"
7. Turn **Let assistants set up integrations** off again. That stops it at once for everyone. Keys and webhooks go on working.

| You want to | Tools |
| --- | --- |
| Know what to send, and how | `get_integration_guide`, `get_domain`, `get_reference_data` |
| Try records without storing them, or find out whether something is known already | `check_records` |
| Load a few records, or take a test back | `load_records`, `delete_source_record` |
| Add an attribute, a rule, a link or a whole domain | `preview_domain`, `save_domain` |
| See who changed a domain, or go back to an old version | `list_domain_versions`, `preview_domain`, `save_domain` |
| Translate codes of the other system | `save_code_list`, `map_codes` |
| Let a system send or read records | `create_api_key`, `list_api_keys`, `revoke_api_key` |
| Send changes to a system | `add_webhook`, `test_webhook`, `list_webhooks`, `set_webhook`, `delete_webhook` |
| See whether it works | `list_sources`, `list_changes`, `list_jobs`, `get_job`, `list_refused_rows` |

An assistant loads at most 200 records at once. For more, use the
[HTTP API](integration.md) or upload a CSV file.

## Security and privacy

- **What an assistant reads leaves your server.** It goes to the company behind the assistant, under the terms of the account that the person has there. Golden records hold names, phone numbers, addresses and whatever else your sources send. Check whether this fits your rules and the law before you turn it on, and whether you need business accounts with the assistant.
- **Everyone decides for themselves.** open-mdm always asks, shows which app is asking and with which account, and sends the permission only to the known address of this assistant.
- **A stranger can send a link that asks for permission.** People should press **Allow** only right after they have started to connect the assistant themselves. The page says so too.
- **Records can contain instructions for an assistant.** A customer could type text into a form that tries to mislead it. That is why assistants cannot export or erase records or manage people, and why every change is recorded with the name of the assistant. A merge can be split and a correction removed, but a pair that was kept apart or split does not come back by itself. For more safety, leave **Let assistants make changes** off.
- **Setting up integrations is the strongest permission.** A webhook sends every later change to an address, and a key to read opens all golden records, both also after the assistant is disconnected. So leave it off unless you are connecting a system, let your assistant ask before each of these tools, and compare the address and the access with what you wanted. The Admin page lists all keys and webhooks.
- **New keys and secrets are part of the chat.** The assistant has to read them to pass them on, so they go to its company too. If that is not acceptable, create them on the Admin page yourself.
- **A connection ends** when the person disconnects it or loses their role, after 30 days without use, and 30 days after the person's last sign-in to open-mdm. So someone who was removed from your sign-in service loses the assistant too, at the latest after 30 days; set their role to "No access" to stop it at once. Turning an assistant off on the Admin page stops all its connections immediately.
- **The audit log** shows who connected which assistant and every change an assistant made. What an assistant reads is not recorded there.
- **There is a limit** of 120 calls per minute and person.

## If something does not work

| What you see | What to do |
| --- | --- |
| Claude: "Couldn't reach the MCP server" | Run the `curl` command [above](#what-the-server-needs) from outside your network. Usually a firewall or bot protection blocks the request, or the address does not end with `/mcp` |
| Claude: "Authorization with the MCP server failed" | The address in Claude has to be exactly the one on the page **AI assistants**. If you changed the domain, remove the connector and add it again, because Claude does not let you edit it |
| "AI assistants are turned off here" or "this assistant is turned off here" | An administrator turns it on under **Admin** |
| "we do not know the app that opened this page" | The app is not in the list. An administrator adds it under **Other apps**. The log of open-mdm has the line `assistant refused` with the redirect URI |
| Gemini: there is no **+ Custom** | Google has not turned it on for this account. A work or school account never has it |
| Gemini: "Access is not provisioned for this application" | The same reason |
| Gemini: the connection is gone after signing in | Go back to the page of Gemini and select **Connect** a second time |
| Gemini: "Session token is expired" | Start again and finish within 15 minutes |
| ChatGPT: new tools are missing, or it still offers old ones | Open the plugin and select **Refresh** |
| "This connection may not make changes" or "may not set up integrations" | Disconnect the assistant on the page **AI assistants**, connect it again and tick **Let it make changes too** or **Let it set up integrations too**. The choices are there only for stewards and administrators, and only if the Admin page allows them |
| The assistant does not use open-mdm | Turn it on in the chat. In Claude use **+ → Connectors**, in ChatGPT and Gemini type `@`. It also helps to mention Open MDM in the question |
| It worked before and now asks to sign in | The connection was removed, was not used for 30 days, or you have not signed in to open-mdm for 30 days. Sign in there and connect it again |

The log of open-mdm has a line for every refused request, with the reason:
`docker logs open-mdm | grep "assistant refused"`.

## Reference for developers

| | |
| --- | --- |
| Transport | Streamable HTTP at `/mcp`, without sessions |
| Protected resource | `/.well-known/oauth-protected-resource/mcp` (RFC 9728) |
| Authorization server | `/.well-known/oauth-authorization-server` (RFC 8414). The code flow with PKCE (`S256`), `resource` (RFC 8707) and `iss` (RFC 9207) |
| Clients | A client ID metadata document, dynamic registration at `/oauth/register`, or an app that an administrator has added |
| Scopes | `mdm.read`, `mdm.write` for changes, `mdm.setup` for integrations |
| Tokens | Access tokens are valid for 1 hour and refresh tokens for 30 days. Refresh tokens change with each use, except for Gemini and for apps with a secret. `/oauth/revoke` ends a connection |

Known assistants are recognized by their redirect URI only, because every app can
claim any name and any client ID:

| Assistant | Redirect URI |
| --- | --- |
| Claude | `https://claude.ai/api/mcp/auth_callback`, and the same on `claude.com` |
| ChatGPT | `https://chatgpt.com/connector_platform_oauth_redirect`, `https://chatgpt.com/connector/oauth/…` |
| Gemini | `https://oauth-redirect.googleusercontent.com/r/user_bound_…` and its variants, and the two addresses of Antigravity |
| App on a computer | `http://localhost`, `http://127.0.0.1` or `http://[::1]` with any port and path |

If a vendor changes its address, add it under **Other apps** until there is an
update, or change the list in [oauth.go](../internal/oauth/oauth.go).

| Tool | Role | Scope | Changes something |
| --- | --- | --- | --- |
| `get_my_profile`, `list_domains`, `search`, `fetch`, `list_records`, `lookup_record`, `list_duplicates`, `get_quality`, `get_reference_data`, `get_integration_guide`, `get_domain`, `list_sources`, `list_changes` | Viewer | `mdm.read` | |
| `list_jobs`, `list_refused_rows`, `get_job` | Steward | `mdm.read` | |
| `list_audit_log`, `list_domain_versions` | Administrator | `mdm.read` | |
| `decide_duplicate`, `split_record`, `correct_value`, `remove_correction`, `map_codes` | Steward | `mdm.write` | Yes |
| `check_records` | Steward | `mdm.setup` | |
| `load_records`, `save_code_list` | Steward | `mdm.setup` | Yes |
| `preview_domain`, `list_api_keys`, `list_webhooks` | Administrator | `mdm.setup` | |
| `save_domain`, `delete_source_record`, `create_api_key`, `revoke_api_key`, `add_webhook`, `test_webhook`, `set_webhook`, `delete_webhook` | Administrator | `mdm.setup` | Yes |

The tools are in [tools.go](../internal/api/tools.go) and
[integration.go](../internal/api/integration.go). A system that works for no
particular person, such as a nightly job, should use an API key and the
[HTTP API](integration.md) instead.
