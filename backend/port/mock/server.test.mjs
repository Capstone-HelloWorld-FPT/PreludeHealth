// Run: node --test backend/port/mock/
import assert from "node:assert/strict"
import { after, before, test } from "node:test"
import { createMock, loadContract, resolve, sample } from "./server.mjs"

const contract = loadContract()
const server = createMock(contract)
let base

before(async () => {
  await new Promise((done) => server.listen(0, "127.0.0.1", done))
  base = `http://127.0.0.1:${server.address().port}`
})
after(() => server.close())

const signedIn = { authorization: "Bearer mock" }
const post = (path, body, headers = {}) =>
  fetch(base + path, { method: "POST", body: JSON.stringify(body), headers: { "content-type": "application/json", ...headers } })
const cookieHeader = (response) => response.headers.getSetCookie().map((cookie) => cookie.split(";")[0]).join("; ")

test("a person signs in, reads their account, refreshes and signs out", async () => {
  assert.equal((await fetch(`${base}/api/auth/me`)).status, 401)
  assert.equal((await post("/api/auth/session/tokens")).status, 401)

  const login = await post("/api/auth/session", { email: "receptionist@example.test", password: "secret-1" })
  assert.equal(login.status, 201)
  const cookie = cookieHeader(login)
  const { exp } = JSON.parse(Buffer.from(cookie.split("=")[1].split(".")[1], "base64url"))
  assert.ok(exp > Date.now() / 1000 + 60, "the web app must not see the token as expired")

  const me = await fetch(`${base}/api/auth/me`, { headers: { cookie } })
  assert.equal((await me.json()).account.last_name, "Nguyễn")

  const refreshed = await post("/api/auth/session/tokens", undefined, { cookie })
  const roles = await fetch(`${base}/api/me/roles`, { headers: { cookie: cookieHeader(refreshed) } })
  assert.deepEqual((await roles.json()).access.roles, ["receptionist"])

  const logout = await fetch(`${base}/api/auth/session`, { method: "DELETE", headers: { cookie } })
  assert.equal(logout.status, 204)
  assert.ok(logout.headers.getSetCookie().every((value) => value.includes("Max-Age=0")))
})

test("the old session paths still work", async () => {
  const login = await post("/api/auth/login", { email: "doctor@example.test", password: "secret-1" })
  assert.equal(login.status, 200)
  const cookie = cookieHeader(login)
  assert.equal((await post("/api/auth/refresh", undefined, { cookie })).status, 200)
  assert.equal((await post("/api/auth/logout", undefined, { cookie })).headers.getSetCookie().length, 2)
})

test("a client can ask for any response the contract describes", async () => {
  const path = "/api/visits/0199b2ab-5edd-70c9-8a01-3e9f3cbc3f5c/check-in"
  const conflict = await fetch(base + path, { method: "PUT", headers: { ...signedIn, prefer: "code=409" } })
  assert.equal(conflict.status, 409)
  assert.equal((await conflict.json()).code, "wrong_state")

  const chosen = await post("/api/visits?__code=409&__example=setting_missing", {}, signedIn)
  assert.deepEqual([chosen.status, (await chosen.json()).code], [409, "setting_missing"])

  const unknown = await post("/api/visits?__code=418", {}, signedIn)
  assert.equal(unknown.status, 400)
})

test("a wrong body is refused with the fields that are wrong", async () => {
  const response = await post("/api/doctor-waitlist", { patient: "typo" }, signedIn)
  assert.equal(response.status, 422)
  assert.deepEqual(Object.keys((await response.json()).errors).sort(), ["patient", "patient_id"])
  assert.equal((await fetch(`${base}/api/nothing`, { headers: signedIn })).status, 404)
  assert.equal((await fetch(`${base}/api/clinic`, { method: "DELETE", headers: signedIn })).status, 405)
})

test("every operation answers its example request with a success", async () => {
  for (const [path, operations] of Object.entries(contract.paths)) {
    for (const [method, operation] of Object.entries(operations)) {
      const schema = operation.requestBody?.content["application/json"].schema
      const cookie = "prelude_refresh_token=a.e30.c"
      const response = await fetch(base + path.replace(/\{\w+\}/g, "1"), {
        method: method.toUpperCase(),
        redirect: "manual",
        headers: { ...signedIn, cookie },
        body: schema ? JSON.stringify(sample(contract, resolve(contract, schema))) : undefined,
      })
      const text = await response.text()
      assert.ok(response.status < 400, `${method} ${path}: ${response.status} ${text}`)
      assert.ok(!text.includes('"…"') || operation["x-status"] === "live", `${method} ${path} has a placeholder example`)
    }
  }
})

test("the page lists every operation", async () => {
  const page = await (await fetch(base)).text()
  const operations = Object.values(contract.paths).flatMap((methods) => Object.keys(methods))
  assert.equal(page.split("<details").length - 1, operations.length)
})
