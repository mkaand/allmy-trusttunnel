import { chromium } from "playwright";
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import path from "node:path";
test("responsive dashboard and client editor", async () => {
  const b = await chromium.launch({ headless: true });
  try {
    const p = await b.newPage({ colorScheme: "light" });
    p.setDefaultTimeout(7500);
    const errors = [];
    p.on("pageerror", (e) => errors.push(e.message));
    let body;
    const client = {
      Type: "Tablet",
      Slug: "example-device",
      Label: "Example Tablet",
      Notes: "",
      Enabled: true,
      Created: 0,
      Modified: 0,
    };
    const snap = {
      Revision: "test-revision",
      ReadOnly: false,
      State: "active",
      Zone: "UTC",
      Server: "test",
      Manager: "test",
      Expires: "2030-01-01",
      Hostname: "vpn.example.com",
      Address: "192.0.2.10",
      Transport: "http2",
      Stats: {Connections:1,Received:3000,Sent:9000,Sampled:120,Epoch:"test-epoch",Users:{"example-device":{Connections:1,Received:1000,Sent:5000}}},
      Clients: [client],
      Access: "local",
      Retention: 90,
      Refreshed: 0,
    };
    await p.route("**/*", async (r) => {
      const url = new URL(r.request().url());
      if (url.hostname !== "manager.example.com") return r.abort();
      if (url.pathname === "/api/overview") return r.fulfill({ json: snap });
      if (url.pathname === "/api/traffic") return r.fulfill({ json: [{At:100,Epoch:"test-epoch",Connections:1,Received:0,Sent:0},{At:120,Epoch:"test-epoch",Connections:1,Received:3000,Sent:9000}] });
      if (url.pathname === "/api/trail")
        return r.fulfill({
          json: [
            {
              Actor: "operator",
              Action: "discover",
              Subject: client.Slug,
              Result: "observed",
              When: 0,
            },
          ],
        });
      if (url.pathname === "/api/clients") {
        body = r.request().postDataJSON();
        return r.fulfill({ json: {} });
      }
      const name = url.pathname === "/" ? "/index.html" : url.pathname;
      return r.fulfill({
        path: path.resolve("../cmd/panel/assets", "." + name),
      });
    });
    await p.goto("https://manager.example.com");
    await p.getByText("Server online").waitFor();
    await p.getByRole("img",{name:"Recent measured download and upload bitrate"}).waitFor();
    assert.ok(await p.getByText("3.6 Kbps · 9.0 KB").isVisible());
    const open = async (name) =>
      p.getByRole("link", { name, exact: true }).click();
    for (const width of [1366, 820, 390, 320]) {
      await p.setViewportSize({ width, height: 900 });
      for (const name of [
        "Overview",
        "Devices",
        "Activity",
        "Settings",
        "About",
      ]) {
        await open(name);
        await p.getByRole("heading", { name, exact: true }).waitFor();
        assert.equal(
          await p.evaluate(
            () => document.documentElement.scrollWidth > innerWidth,
          ),
          false,
          width + " " + name,
        );
        if (
          process.env.CAPTURE &&
          name === "Overview" &&
          [1366, 390].includes(width)
        )
          await p.screenshot({
            path: path.join(process.env.CAPTURE, width + ".png"),
            fullPage: true,
          });
      }
    }
    await p.getByRole("switch", {name:"Switch to dark theme"}).click();
    await p.reload();
    await p.locator('html[data-theme="dark"][data-theme-mode="dark"]').waitFor();
    await p.getByRole("switch", {name:"Switch to light theme"}).click();
    await p.locator('html[data-theme="light"][data-theme-mode="light"]').waitFor();
    await p.getByRole("button", {name:"Use automatic system theme"}).click();
    await p.reload();
    await p.locator('html[data-theme="light"][data-theme-mode="system"]').waitFor();
    await p.emulateMedia({colorScheme:"dark"});
    await p.locator('html[data-theme="dark"][data-theme-mode="system"]').waitFor();
    await open("Devices");
    await p.getByLabel("Edit client").click();
    const form = p.locator("dialog");
    await form.getByLabel("Display name").fill("Example device");
    assert.equal(await form.locator(".warn").count(), 0);
    await form.getByLabel("Username").fill("example-tablet");
    await form.locator(".warn").waitFor();
    await form.getByRole("checkbox").check();
    await form.getByText("Save changes").click();
    await form.waitFor({ state: "detached" });
    assert.equal(body.NewSlug, "example-tablet");
    assert.equal(body.Confirm, true);
    snap.Access = "proxy";
    await p.reload();
    await p.getByLabel("Edit client").waitFor();
    await open("Settings");
    await p.getByText("Administrator").waitFor();
    assert.equal(await p.getByLabel("Activity retention").isDisabled(), false);
    await open("Devices");
    snap.ReadOnly = true;
    snap.Server = "1.4.0";
    await p.reload();
    await p.getByText("Unsupported endpoint", {exact:true}).waitFor();
    assert.equal(await p.getByLabel("Edit client").count(), 0);
    snap.Revision = "";
    await p.reload();
    await p.getByText("Diagnostic preview", {exact:true}).waitFor();
    assert.equal(await p.getByLabel("Edit client").count(), 0);
    assert.ok(await p.getByText("Add client").isDisabled());
    assert.deepEqual(errors, []);
  } finally {
    await b.close();
  }
});
