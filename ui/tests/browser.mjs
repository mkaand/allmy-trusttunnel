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
      State: "active",
      Zone: "UTC",
      Server: "test",
      Manager: "test",
      Expires: "2030-01-01",
      Hostname: "vpn.example.com",
      Address: "192.0.2.10",
      Transport: "http2",
      Stats: {},
      Clients: [client],
      Access: "local",
      Retention: 90,
      Refreshed: 0,
    };
    await p.route("**/*", async (r) => {
      const url = new URL(r.request().url());
      if (url.hostname !== "manager.example.com") return r.abort();
      if (url.pathname === "/api/overview") return r.fulfill({ json: snap });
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
    for (const mode of ["dark", "light", "system"]) {
      await p.getByRole("button", { name: mode, exact: true }).click();
      await p.reload();
      await p.locator('html[data-theme="' + mode + '"]').waitFor();
    }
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
    snap.ReadOnly = true;
    await p.reload();
    await p.getByText("Read-only preview").waitFor();
    assert.equal(await p.getByLabel("Edit client").count(), 0);
    assert.ok(await p.getByText("Add client").isDisabled());
    assert.deepEqual(errors, []);
  } finally {
    await b.close();
  }
});
