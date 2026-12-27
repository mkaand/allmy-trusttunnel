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
    let body, failure, submissions=0, newerHistory=false;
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
      Protocols:["http1","http2"],
      Stats: {Connections:1,Received:9000,Sent:3000,Sampled:120,Epoch:"test-epoch",Users:{"example-device":{Connections:1,Received:5000,Sent:1000}}},
      Clients: [client],
      Access: "local",
      Retention: 90,
      Refreshed: 0,
    };
    await p.route("**/*", async (r) => {
      const url = new URL(r.request().url());
      if (url.hostname !== "manager.example.com") return r.abort();
      if (url.pathname === "/api/overview") return r.fulfill({ json: snap });
      if (url.pathname === "/api/traffic") {
        const perClient=!!url.searchParams.get("client");
        const rows=[{At:100,Epoch:"test-epoch",Connections:1,Received:0,Sent:0},{At:120,Epoch:"test-epoch",Connections:1,Received:perClient?5000:9000,Sent:perClient?1000:3000}];
        if(newerHistory)rows.push({At:140,Epoch:"test-epoch",Connections:2,Received:perClient?7500:14000,Sent:perClient?1000:3000});
        return r.fulfill({json:rows});
      }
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
        submissions++;
        if(failure)return r.fulfill({status:409,json:{code:failure}});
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
    assert.ok(await p.getByText("1.2 Kbps · 3.0 KB").isVisible());
    assert.ok(await p.getByText("HTTP/1.1 over TLS · HTTP/2 over TLS", {exact:false}).isVisible());
    const chart=p.getByRole("img",{name:"Recent measured download and upload bitrate"});
    const traffic=p.locator(".traffic-card");
    const activity=p.getByRole("heading",{name:"Recent activity"});
    const tb=await traffic.boundingBox(), ab=await activity.boundingBox();
    assert.ok(tb.y+tb.height<ab.y);
    const cb=await chart.boundingBox();
    await chart.hover({position:{x:cb.width-14,y:80}});
    const tooltip=p.getByRole("tooltip");
    await tooltip.waitFor();
    assert.ok((await tooltip.innerText()).includes("3.6 Kbps"));
    assert.ok((await tooltip.innerText()).includes("1.2 Kbps"));
    assert.ok((await tooltip.innerText()).includes("UTC"));
    assert.ok(await p.getByTestId("traffic-crosshair").isVisible());
    await p.getByRole("button",{name:"Download",exact:true}).click();
    assert.equal(await p.getByRole("button",{name:"Download",exact:true}).getAttribute("aria-pressed"),"false");
    await p.getByRole("button",{name:"Download",exact:true}).click();
    await chart.focus();
    await chart.press("Home");
    assert.ok((await tooltip.innerText()).includes("N/A"));
    await chart.press("End");
    assert.ok((await tooltip.innerText()).includes("3.6 Kbps"));
    await p.setViewportSize({width:390,height:900});
    const mobile=await chart.boundingBox();
    await chart.dispatchEvent("pointerdown",{pointerType:"touch",clientX:mobile.x+mobile.width-14,clientY:mobile.y+80});
    assert.ok((await tooltip.innerText()).includes("3.6 Kbps"));
    await p.getByLabel("Traffic scope").selectOption("example-device");
    await p.getByText("2.0 Kbps · 5.0 KB").waitFor();
    assert.ok(await p.getByText("0.4 Kbps · 1.0 KB").isVisible());
    await p.getByLabel("Traffic scope").selectOption("");
    await p.getByText("3.6 Kbps · 9.0 KB").waitFor();
    // Collector advanced while the overview was in flight. The cards and chart
    // must use the same newer observation (including real zero upload).
    newerHistory=true;
    await p.reload();
    await p.getByText("2.0 Kbps · 14.0 KB").waitFor();
    assert.ok(await p.getByText("0.0 Kbps · 3.0 KB").isVisible());
    await p.getByRole("img",{name:"Recent measured download and upload bitrate"}).focus();
    await p.getByRole("img",{name:"Recent measured download and upload bitrate"}).press("End");
    assert.ok((await p.getByRole("tooltip").innerText()).includes("2.0 Kbps"));
    assert.ok((await p.getByRole("tooltip").innerText()).includes("0.0 Kbps"));
    await p.getByLabel("Traffic scope").selectOption("example-device");
    await p.getByText("1.0 Kbps · 7.5 KB").waitFor();
    assert.ok(await p.getByText("0.0 Kbps · 1.0 KB").isVisible());
    newerHistory=false;
    const originalStats=snap.Stats;
    snap.Stats={Status:"http1_required"};
    await p.reload();
    await p.getByText("Telemetry unavailable: TrustTunnel 1.3.1 requires HTTP/1.1",{exact:false}).waitFor();
    snap.Stats=originalStats;
    await p.reload();
    await p.getByText("3.6 Kbps · 9.0 KB").waitFor();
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
    await p.getByRole("button",{name:"Add client",exact:true}).click();
    const create=p.locator("dialog");
    await create.getByLabel("Display name").fill("New Device");
    const fillUsername=async name=>{
      await create.getByLabel("Username").fill(name);
      await create.getByRole("checkbox").check();
    };
    const submitCreate=()=>create.getByRole("button",{name:"Add client",exact:true}).click();
    await fillUsername("bad..name");
    await submitCreate();
    assert.ok((await create.getByRole("alert").innerText()).includes("consecutive dots"));
    assert.equal(submissions,0);
    await fillUsername("example-device");
    await submitCreate();
    assert.ok((await create.getByRole("alert").innerText()).includes("already exists"));
    assert.equal(submissions,0);
    await fillUsername("new-device");
    failure="export_rejected";
    await submitCreate();
    await create.getByText("Endpoint profile validation failed",{exact:false}).waitFor();
    failure="private backend details";
    await submitCreate();
    await create.getByText("The result of the change could not be confirmed",{exact:false}).waitFor();
    assert.ok(!(await create.getByRole("alert").innerText()).includes(failure));
    failure=undefined;
    await submitCreate();
    await create.waitFor({state:"detached"});
    assert.equal(body.Action,"create");
    assert.equal(body.Slug,"new-device");
    assert.ok(!("Password" in body));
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
