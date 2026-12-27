// Serves the contract in ../contract as a fake backend, so clients can be built before the real API exists.
//
//   node backend/port/mock/server.mjs                 http://localhost:8000
//   PORT=8010 node backend/port/mock/server.mjs       another port
//
// Needs Node 20 or later and no packages. It keeps no state: every call returns the contract's example. See ../README.md.
import { readFileSync, readdirSync } from "node:fs"
import { createServer } from "node:http"
import { fileURLToPath } from "node:url"
import { docsPage } from "./docs.mjs"

const CONTRACT = fileURLToPath(new URL("../contract/", import.meta.url))
const ACCESS_COOKIE = "prelude_access_token"
const REFRESH_COOKIE = "prelude_refresh_token"
const MAX_BODY_BYTES = 1024 * 1024

/** The contract as one OpenAPI document. Schema names are unique across files, which tests/contract.rs checks. */
export function loadContract() {
  const merged = {
    openapi: "3.1.0",
    info: {
      title: "PreludeHealth API",
      version: "0.1.0-draft",
      description: "Gửi lại đúng lệnh PUT cũ thì nhận kết quả như lần đầu, không làm lại việc đó. `409` chỉ khi nội dung khác với lần trước hoặc sai trạng thái.",
    },
    tags: [],
    paths: {},
    components: { schemas: {}, responses: {}, examples: {}, securitySchemes: {} },
    security: [{ cookie: [] }, { bearer: [] }],
  }
  for (const file of readdirSync(CONTRACT).filter((name) => name.endsWith(".json")).sort()) {
    const text = readFileSync(CONTRACT + file, "utf8").replaceAll('"shared.json#/', '"#/')
    const { info, paths, components } = JSON.parse(text)
    if (Object.keys(paths).length > 0) {
      merged.tags.push({ name: file.replace(".json", ""), "x-title": info.title.replace("PreludeHealth API: ", ""), description: info.description })
    }
    Object.assign(merged.paths, paths)
    for (const kind of Object.keys(components)) Object.assign(merged.components[kind], components[kind])
  }
  return merged
}

export function resolve(contract, value) {
  if (!value?.$ref) return value
  return resolve(contract, value.$ref.slice(2).split("/").reduce((node, key) => node[key], contract))
}

/** Builds the example a schema describes: its own example first, then the first allowed value. */
export function sample(contract, schema) {
  if (schema.examples) return schema.examples[0]
  if (schema.$ref) return sample(contract, resolve(contract, schema))
  if (schema.anyOf) return sample(contract, schema.anyOf[0])
  if (schema.enum) return schema.enum[0]

  switch ([schema.type].flat()[0]) {
    case "object":
      return Object.fromEntries(Object.entries(schema.properties ?? {}).map(([key, value]) => [key, sample(contract, value)]))
    case "array":
      return [sample(contract, schema.items)]
    case "boolean":
      return true
    case "integer":
      return 1
    case "number":
      return 1.5
    case "string":
      return { date: "2027-01-05", "date-time": "2027-01-05T02:00:00Z" }[schema.format] ?? "…"
    default:
      return null
  }
}

function compileRoutes(contract) {
  return Object.entries(contract.paths)
    .map(([path, operations]) => ({
      operations,
      parameters: path.split("{").length - 1,
      pattern: new RegExp(`^${path.replace(/\{\w+\}/g, "[^/]+")}$`),
    }))
    .sort((a, b) => a.parameters - b.parameters)
}

/** Reads `Prefer: code=409, example=slot_full`, or `?__code=409&__example=slot_full` where headers can't be set. */
function wantedResponse(request, url) {
  const prefer = Object.fromEntries(
    (request.headers.prefer ?? "").split(",").map((part) => part.split("=").map((text) => text.trim())),
  )
  return { code: url.searchParams.get("__code") ?? prefer.code, example: url.searchParams.get("__example") ?? prefer.example }
}

function cookiesOf(request) {
  return Object.fromEntries((request.headers.cookie ?? "").split(";").map((part) => part.trim().split(/=(.*)/s)))
}

/** Unsigned and shaped like the real token, because the web app reads `exp` from it. The real API refuses it. */
function fakeToken(role, seconds) {
  const encode = (value) => Buffer.from(JSON.stringify(value)).toString("base64url")
  return [encode({ alg: "none", typ: "JWT" }), encode({ role, exp: Math.floor(Date.now() / 1000) + seconds }), "mock"].join(".")
}

function roleIn(token) {
  try {
    return JSON.parse(Buffer.from(token.split(".")[1], "base64url").toString()).role
  } catch {
    return undefined
  }
}

function sessionCookies(role) {
  const cookie = (name, seconds) => `${name}=${fakeToken(role, seconds)}; Path=/; HttpOnly; SameSite=Lax; Max-Age=${seconds}`
  return [cookie(ACCESS_COOKIE, 15 * 60), cookie(REFRESH_COOKIE, 7 * 24 * 3600)]
}

// Each has an old name, which the contract marks `deprecated`.
const REFRESHING = ["accounts.post_api_auth_session_tokens", "accounts.post_api_auth_refresh"]
const SIGNING_OUT = ["accounts.delete_api_auth_session", "accounts.post_api_auth_logout"]

const CLEARED_COOKIES = [ACCESS_COOKIE, REFRESH_COOKIE].map((name) => `${name}=; Path=/; HttpOnly; SameSite=Lax; Max-Age=0`)

/** The missing and unknown top-level fields. The real API checks far more than this. */
export function bodyErrors(contract, operation, body) {
  const media = operation.requestBody?.content["application/json"]
  if (!media) return {}
  const schema = resolve(contract, media.schema)
  if (body === null || typeof body !== "object" || Array.isArray(body)) return { body: ["Cần một JSON object."] }

  const missing = (schema.required ?? []).filter((field) => body[field] === undefined || body[field] === null)
  const unknown = Object.keys(body).filter((field) => !(field in schema.properties))
  return Object.fromEntries([
    ...missing.map((field) => [field, ["Trường này là bắt buộc."]]),
    ...unknown.map((field) => [field, ["Hợp đồng API không có trường này."]]),
  ])
}

async function readJson(request) {
  const chunks = []
  let size = 0
  for await (const chunk of request) {
    size += chunk.length
    if (size > MAX_BODY_BYTES) return null
    chunks.push(chunk)
  }
  try {
    return JSON.parse(Buffer.concat(chunks).toString())
  } catch {
    return null
  }
}

function responseBody(contract, response, exampleName) {
  const media = response.content?.["application/json"]
  if (!media) return undefined
  const example = media.examples?.[exampleName] ?? Object.values(media.examples ?? {})[0]
  return resolve(contract, example)?.value ?? media.example ?? sample(contract, media.schema)
}

export function createMock(contract = loadContract()) {
  const routes = compileRoutes(contract)
  const page = docsPage(contract)

  return createServer(async (request, response) => {
    const url = new URL(request.url, "http://mock")
    const send = (status, body, headers = {}) => {
      response.writeHead(status, { "content-type": "application/json; charset=utf-8", "x-mock": "true", ...headers })
      response.end(body === undefined ? undefined : JSON.stringify(body))
    }

    if (url.pathname === "/") {
      response.writeHead(200, { "content-type": "text/html; charset=utf-8" })
      return response.end(page)
    }
    if (url.pathname === "/openapi.json") return send(200, contract)
    if (url.pathname === "/up") return send(200, { status: "mock" })

    const route = routes.find(({ pattern }) => pattern.test(url.pathname))
    if (!route) return send(404, { message: `Hợp đồng API không có ${url.pathname}` })
    const operation = route.operations[request.method.toLowerCase()]
    if (!operation) return send(405, { message: `Hợp đồng API không có ${request.method} ${url.pathname}` })

    const body = await readJson(request)
    const wanted = wantedResponse(request, url)
    const cookies = cookiesOf(request)
    const token = cookies[ACCESS_COOKIE] ?? request.headers.authorization?.replace(/^Bearer /i, "")
    const refreshing = REFRESHING.includes(operation.operationId)
    const isPublic = operation.security?.length === 0

    let status = wanted.code
    let errors = {}
    if (!status) {
      errors = bodyErrors(contract, operation, body)
      if ((!isPublic && !token) || (refreshing && !cookies[REFRESH_COOKIE])) status = "401"
      else if (Object.keys(errors).length > 0) status = "422"
      else status = Object.keys(operation.responses).find((code) => code < "400")
    }

    const described = resolve(contract, operation.responses[status])
    if (!described) return send(400, { message: `API này không có mã ${status}. Các mã có: ${Object.keys(operation.responses).join(", ")}` })

    const answer = responseBody(contract, described, wanted.example)
    if (status === "422" && Object.keys(errors).length > 0) answer.errors = errors
    if (status === "302") return send(302, undefined, { location: "/" })
    if (status >= "400" || !operation.operationId.startsWith("accounts.")) return send(Number(status), answer)

    // Signing in as doctor@example.test returns that role from /api/me/roles.
    const knownRoles = contract.components.schemas.MyRoles.properties.roles.items.enum
    if (operation.operationId === "accounts.get_api_me_roles" && knownRoles.includes(roleIn(token))) {
      answer.access.roles = [roleIn(token)]
    }
    const headers = {}
    if (SIGNING_OUT.includes(operation.operationId)) headers["set-cookie"] = CLEARED_COOKIES
    else if (isPublic && answer?.account) {
      headers["set-cookie"] = sessionCookies(refreshing ? roleIn(cookies[REFRESH_COOKIE]) : body?.email?.split("@")[0])
    }
    return send(Number(status), answer, headers)
  })
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const port = Number(process.env.PORT ?? 8000)
  createMock().listen(port, () => console.log(`Mock API: http://localhost:${port} (API list), /openapi.json (for tools)`))
}
