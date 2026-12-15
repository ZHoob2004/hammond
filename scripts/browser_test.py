"""Real browser regression tests against the production image after scripts/smoke.py.

Usage: python scripts/browser_test.py http://127.0.0.1:3000
All accounts and records must come from the smoke test, never production.
"""
import base64
from datetime import datetime, timezone
import json
import os
from pathlib import Path
import re
import sys
import unittest
from urllib.parse import parse_qs, urlsplit

from playwright.sync_api import expect, sync_playwright

BASE = sys.argv.pop(1).rstrip("/")
EMAIL = "smoke@example.test"
PASSWORD = "smoke-test-only-password"
ARTIFACTS = Path(os.environ.get("HAMMOND_E2E_ARTIFACTS", "browser-artifacts"))


class BrowserRegression(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.playwright = sync_playwright().start()
        cls.browser = cls.playwright.chromium.launch()
        ARTIFACTS.mkdir(parents=True, exist_ok=True)

    @classmethod
    def tearDownClass(cls):
        cls.browser.close()
        cls.playwright.stop()

    def setUp(self):
        self.context = self.browser.new_context(
            base_url=BASE, locale="en-US", timezone_id="UTC",
            viewport={"width": 1440, "height": 900},
        )
        self.context.set_default_timeout(15000)
        self.context.tracing.start(screenshots=True, snapshots=True)
        self.page = self.context.new_page()
        self.messages = []
        self.page.on("console", lambda message: self.messages.append(f"{message.type}: {message.text}"))
        self.page.on("pageerror", lambda error: self.messages.append(f"pageerror: {error}"))
        self.addCleanup(self.context.close)
        self.addCleanup(self.save_diagnostics)

    def save_diagnostics(self):
        # Retain screenshots/trace for failures (unittest errors are recorded before cleanups).
        result = self._outcome.result
        failed = any(test is self for test, _ in result.errors + result.failures)
        if failed:
            self.page.screenshot(path=str(ARTIFACTS / f"{self._testMethodName}.png"))
            self.context.tracing.stop(path=str(ARTIFACTS / f"{self._testMethodName}.zip"))
            (ARTIFACTS / f"{self._testMethodName}.log").write_text("\n".join(self.messages), encoding="utf-8")
        else:
            self.context.tracing.stop()

    def fill_login(self, password=PASSWORD):
        self.page.locator('input[name="username"]').fill(EMAIL)
        self.page.locator('input[name="password"]').fill(password)
        self.page.locator('button[type="submit"]').click()

    def login(self):
        self.page.goto("/login")
        self.fill_login()
        expect(self.page).to_have_url(BASE + "/")
        expect(self.page.get_by_text("Your Vehicles", exact=True)).to_be_visible()

    def test_01_login_failure_and_logout(self):
        self.page.goto("/login")
        self.fill_login("wrong-test-password")
        expect(self.page.get_by_text("There was an error logging in to your account.", exact=False)).to_be_visible()
        expect(self.page).to_have_url(BASE + "/login")
        self.fill_login()
        expect(self.page.get_by_text("Your Vehicles", exact=True)).to_be_visible()
        self.page.get_by_text("Log out", exact=True).click()
        expect(self.page.locator('input[name="username"]')).to_be_visible()
        self.assertIsNone(self.page.evaluate("JSON.parse(localStorage.getItem('auth.currentUser'))"))

    def test_02_protected_route_and_settings(self):
        self.page.goto("/settings?regression=1")
        expect(self.page).to_have_url(re.compile(r"/login\?"))
        self.fill_login()
        expect(self.page).to_have_url(BASE + "/settings?regression=1")
        expect(self.page.get_by_text("Your Settings", exact=True)).to_be_visible()
        expect(self.page.locator('select:has(option[value="MM/dd/yyyy"])')).to_be_visible()
        self.page.reload()
        expect(self.page.get_by_text("Your Settings", exact=True)).to_be_visible()

    def test_03_vehicle_history_and_mileage_report(self):
        self.login()
        expect(self.page.get_by_text("CI sedan - CI-001", exact=True)).to_be_visible()
        self.page.get_by_role("link", name="Details", exact=True).click()
        expect(self.page.get_by_text("Past Fillups", exact=True)).to_be_visible()
        expect(self.page.get_by_text("10300 Mi", exact=True).first).to_be_visible()
        expect(self.page.get_by_text("Maintenance", exact=True)).to_be_visible()
        expect(self.page.get_by_text("Statistics", exact=True)).to_be_visible()
        # Fixed synthetic dates are outside the default last-30-days filter.
        def all_time_report(response):
            url = urlsplit(response.url)
            query = parse_qs(url.query)
            return ("/mileage" in url.path and response.ok
                    and query.get("since", [""])[0].startswith("1969")
                    and query.get("mileageOption") == ["litre_100km"])

        with self.page.expect_response(all_time_report) as result:
            self.page.locator('select:has(option[value="all_time"])').select_option("all_time")
        report = result.value.json()
        self.assertEqual(len(report), 1, report)
        self.assertAlmostEqual(report[0]["mileage"], 100 * 37.85411784 / (300 * 1.609344), places=4)
        expect(self.page.locator("canvas").first).to_be_visible()

    def test_04_mobile_home_navigation(self):
        self.page.set_viewport_size({"width": 390, "height": 844})
        self.login()
        expect(self.page.get_by_text("CI sedan - CI-001", exact=True)).to_be_visible()
        # Entry actions must be visible without expanding the summary.
        card = self.page.locator(".home-vehicles .card").filter(has_text="CI sedan - CI-001")
        link = card.get_by_role("link", name="Add Fillup", exact=True)
        expect(link).to_be_visible()
        self.assertGreaterEqual(link.bounding_box()["height"], 44)
        link.click()
        expect(self.page.get_by_text("Create Fillup", exact=True).first).to_be_visible()
        expect(self.page.locator('input[type="number"]').first).to_be_visible()


    def test_05_mileage_chart_resize_and_filters(self):
        self.login()
        # The original smoke fixture contains only one economy observation.
        # Add a third fillup so this test can detect reversed rendered axes.
        headers = {"X-Hammond-CSRF": "1"}
        me = self.page.request.get("/api/me", headers=headers).json()
        vehicles = self.page.request.get("/api/me/vehicles", headers=headers).json()
        vehicle = next(v for v in vehicles if v["registration"] == "CI-001")
        entry = self.page.request.post(f"/api/vehicles/{vehicle['id']}/fillups", headers=headers, data={
            "vehicleId": vehicle["id"], "userId": me["id"],
            "date": "2024-01-18T12:00:00Z", "odoReading": 10700,
            "fuelUnit": 2, "fuelQuantity": 10, "perUnitPrice": 3.5,
            "totalAmount": 35, "isTankFull": True, "hasMissedFillup": False,
        })
        self.assertEqual(entry.status, 201, entry.text())
        self.page.get_by_role("link", name="Details", exact=True).click()
        frame = self.page.locator(".mileage-chart-frame")
        canvas = frame.locator("canvas")
        expect(canvas).to_be_visible()
        with self.page.expect_response(lambda response: "/mileage?" in response.url and "mileageOption=mpg" in response.url and response.ok):
            self.page.locator('select:has(option[value="mpg"])').select_option("mpg")
        with self.page.expect_response(lambda response: "/mileage?" in response.url and "1969" in response.url and response.ok):
            self.page.locator('select:has(option[value="all_time"])').select_option("all_time")
        axis = self.page.locator('select:has(option[value="distance"])')
        expect(axis).to_have_value("distance")
        axis.select_option("time")
        expect(axis).to_have_value("time")
        # Check actual Chart.js point positions, not just the input data.
        # Vue-chartjs stores its chart on the chart component instance.
        self.page.wait_for_function("""() => {
          const vm = document.querySelector('.mileage-chart-frame').__vue__;
          const chart = vm && vm.$data._chart;
          if (!chart || chart.data.datasets[0].data.length !== 2) return false;
          const points = chart.data.datasets[0].data;
          const rendered = chart.getDatasetMeta(0).data;
          return points[0].x === Date.parse('2024-01-15T17:00:00Z') &&
            points[1].x === Date.parse('2024-01-18T12:00:00Z') &&
            rendered[0]._model.x < rendered[1]._model.x;
        }""")
        for width in (1440, 390, 320, 1440):
            self.page.set_viewport_size({"width": width, "height": 844})
            self.page.wait_for_function("""() => {
              const frame = document.querySelector('.mileage-chart-frame');
              const canvas = frame.querySelector('canvas');
              const a = frame.getBoundingClientRect(), b = canvas.getBoundingClientRect();
              return a.height > 200 && a.height <= 341 && a.width > 0 &&
                b.width > 0 && b.height > 0 && b.width <= a.width + 2 &&
                b.height <= a.height + 2 && a.right <= innerWidth + 2;
            }""")
            initial = frame.bounding_box()
            self.page.wait_for_timeout(300)
            final = frame.bounding_box()
            self.assertLessEqual(abs(initial["height"] - final["height"]), 1)
            self.assertLessEqual(abs(initial["width"] - final["width"]), 1)
            self.assertLessEqual(canvas.bounding_box()["height"], final["height"] + 2)
        axis.select_option("distance")
        expect(axis).to_have_value("distance")


    def test_06_mileage_time_axis_date_bounds(self):
        self.login()
        # Fixed browser calendar avoids depending on the runner's current day.
        self.page.clock.set_fixed_time(datetime(2026, 12, 14, 12, tzinfo=timezone.utc))
        headers = {"X-Hammond-CSRF": "1"}
        me = self.page.request.get("/api/me", headers=headers).json()
        created = self.page.request.post("/api/vehicles", headers=headers, data={
            "nickname": "Calendar test sedan", "registration": "CAL-001",
            "make": "Example", "model": "Sedan", "fuelUnit": 2, "fuelType": 0,
        })
        self.assertEqual(created.status, 201, created.text())
        vehicle = created.json()
        for date, reading in [
            ("2024-06-01T08:00:00Z", 10000),
            ("2026-12-02T08:00:00Z", 10300),
            ("2026-12-05T08:00:00Z", 10600),
            ("2026-12-11T08:00:00Z", 10900),
        ]:
            response = self.page.request.post(f"/api/vehicles/{vehicle['id']}/fillups", headers=headers, data={
                "vehicleId": vehicle["id"], "userId": me["id"], "date": date,
                "odoReading": reading, "fuelUnit": 2, "fuelQuantity": 10,
                "perUnitPrice": 3.5, "totalAmount": 35, "isTankFull": True,
            })
            self.assertEqual(response.status, 201, response.text())
        self.page.goto(f"/vehicles/{vehicle['id']}")
        axis = self.page.locator('select:has(option[value="distance"])')
        expect(axis).to_be_visible()
        axis.select_option("time")
        select = self.page.locator('select:has(option[value="all_time"])')
        expect(select).to_have_value("past_30_days")

        # Inspect the rendered linear scale, not just its requested options.
        def assert_bounds(start, count=None):
            self.page.wait_for_function("""({start, count}) => {
              const vm = document.querySelector('.mileage-chart-frame')?.__vue__;
              const chart = vm && vm.$data._chart;
              if (!chart) return false;
              const scale = chart.scales['x-axis-0'];
              const end = Date.parse('2026-12-14T23:59:59.999Z');
              if (!scale || scale.min !== Date.parse(start) || scale.max !== end) return false;
              const ticks = scale._ticksToDraw;
              return ticks.length > 0 && ticks[ticks.length - 1].value === end &&
                ticks[ticks.length - 1].label.includes('Dec 14') &&
                (count === null || chart.data.datasets[0].data.length === count);
            }""", arg={"start": start, "count": count})

        assert_bounds("2026-11-14T00:00:00Z", 3)
        for option, start, count in [
            ("this_week", "2026-12-14T00:00:00Z", 0),
            ("this_month", "2026-12-01T00:00:00Z", 3),
            ("past_3_months", "2026-09-14T00:00:00Z", 3),
            ("this_year", "2026-01-01T00:00:00Z", 3),
            ("all_time", "2024-06-01T00:00:00Z", 3),
        ]:
            with self.page.expect_response(lambda response: "/mileage?" in response.url and response.ok):
                select.select_option(option)
            assert_bounds(start, count)
        axis.select_option("distance")
        self.page.wait_for_function("""() => {
          const chart = document.querySelector('.mileage-chart-frame').__vue__.$data._chart;
          const scale = chart.scales['x-axis-0'];
          return scale.max < 100000 && scale.min > 0;
        }""")


    def test_07_vehicle_and_entry_distance_units(self):
        self.login()
        headers = {"X-Hammond-CSRF": "1"}
        me = self.page.request.get("/api/me", headers=headers).json()
        created = self.page.request.post("/api/vehicles", headers=headers, data={
            "nickname": "Kilometre test", "registration": "DIST-001",
            "make": "Example", "model": "Sedan", "fuelUnit": 2, "fuelType": 0, "distanceUnit": 1,
        })
        self.assertEqual(created.status, 201, created.text())
        vehicle = created.json()
        response = self.page.request.post(f"/api/vehicles/{vehicle['id']}/fillups", headers=headers, data={
            "vehicleId": vehicle["id"], "userId": me["id"], "date": "2024-03-01T12:00:00Z",
            "odoReading": 1000, "fuelUnit": 2, "fuelQuantity": 10,
            "perUnitPrice": 3.5, "totalAmount": 35, "isTankFull": True, "distanceUnit": 0,
        })
        self.assertEqual(response.status, 201, response.text())
        self.page.goto(f"/vehicles/{vehicle['id']}")
        expect(self.page.get_by_text("1000 Mi", exact=True)).to_be_visible()
        self.page.wait_for_function("""() => {
          const vm = document.querySelector('.mileage-chart-frame')?.__vue__;
          return vm && vm.$data._chart && vm.$data._chart.scales['x-axis-0'].options.scaleLabel.labelString === 'Odometer (km)';
        }""")
        self.page.goto("/")
        card = self.page.locator(".card").filter(has_text="Kilometre test")
        expect(card.get_by_text("Kilometre test - DIST-001", exact=True)).to_be_visible()
        card.get_by_role("link", name="Add Fillup", exact=True).click()
        unit = self.page.locator('select:has(option:text-is("Mi"))')
        expect(unit).to_have_value("1")
        expect(self.page.locator('input[type="number"]').last).to_have_value("1609")
        unit.select_option("0")
        expect(self.page.locator('input[type="number"]').last).to_have_value("1000")
        self.page.goto(f"/vehicles/{vehicle['id']}")
        expect(self.page.get_by_text("1000 Mi", exact=True)).to_be_visible()


    def test_08_saved_fuel_economy_preference(self):
        self.login()
        self.page.goto("/settings")
        selector = self.page.locator('select:has(option[value="mpg"])')
        expect(selector).to_have_value("litre_100km")
        selector.select_option("mpg")
        with self.page.expect_response(lambda r: r.url.endswith("/api/me/settings") and r.ok):
            self.page.locator("form").first.locator('button[type="submit"]').click()
        self.page.reload()
        expect(selector).to_have_value("mpg")
        headers = {"X-Hammond-CSRF": "1"}
        vehicles = self.page.request.get("/api/me/vehicles", headers=headers).json()
        first = next(v for v in vehicles if v["registration"] == "CI-001")
        second = next(v for v in vehicles if v["registration"] == "CAL-001")
        self.page.goto(f"/vehicles/{first['id']}")
        expect(selector).to_have_value("mpg")
        self.page.wait_for_function("""() => {
          const vm = document.querySelector('.mileage-chart-frame')?.__vue__;
          return vm && vm.$data._chart && vm.$data._chart.data.datasets[0].label.includes('MPG (US)');
        }""")
        selector.select_option("km_litre")
        expect(selector).to_have_value("km_litre")
        self.assertEqual(self.page.request.get("/api/me", headers=headers).json()["fuelEconomyFormat"], "mpg")
        self.page.reload()
        expect(selector).to_have_value("mpg")
        self.page.goto(f"/vehicles/{second['id']}")
        expect(selector).to_have_value("mpg")

        # A different account in the same browser must not inherit the
        # previous account's cached preference.
        response = self.page.request.post("/api/register", headers=headers, data={
            "email": "preference-driver@example.test", "name": "Preference driver",
            "password": "preference-test-password", "role": 1,
        })
        self.assertEqual(response.status, 201, response.text())
        self.page.get_by_text("Log out", exact=True).click()
        expect(self.page.locator('input[name="username"]')).to_be_visible()
        self.page.locator('input[name="username"]').fill("preference-driver@example.test")
        self.page.locator('input[name="password"]').fill("preference-test-password")
        self.page.locator('button[type="submit"]').click()
        expect(self.page).to_have_url(BASE + "/")
        self.page.goto("/settings")
        expect(selector).to_have_value("litre_100km")


    def test_09_vehicle_owner_actions_and_edit(self):
        self.login()
        headers = {"X-Hammond-CSRF": "1"}
        owner = self.page.request.get("/api/me", headers=headers).json()
        created = self.page.request.post("/api/vehicles", headers=headers, data={
            "nickname": "Owner actions", "registration": "OWNER-001", "make": "Example",
            "model": "Van", "fuelUnit": 2, "fuelType": 0, "distanceUnit": 0,
        })
        self.assertEqual(created.status, 201, created.text())
        vehicle = created.json()
        path = f"/vehicles/{vehicle['id']}"
        fillup = self.page.request.post("/api" + path + "/fillups", headers=headers, data={
            "vehicleId": vehicle["id"], "userId": owner["id"], "date": "2024-03-01T12:00:00Z",
            "odoReading": 1000, "fuelUnit": 2, "fuelQuantity": 10, "perUnitPrice": 3.5,
            "totalAmount": 35, "isTankFull": True, "distanceUnit": 0,
        })
        self.assertEqual(fillup.status, 201, fillup.text())
        self.page.goto(path)
        edit = self.page.get_by_role("link", name="Edit Vehicle", exact=True)
        expect(edit).to_be_visible()
        expect(self.page.get_by_role("button", name="Share vehicle", exact=True)).to_be_visible()
        expect(self.page.get_by_role("button", name="Delete Vehicle", exact=True)).to_be_visible()
        edit.click()
        expect(self.page).to_have_url(BASE + path + "/edit")
        unit = self.page.locator('select:has(option:text-is("Use account distance unit"))')
        expect(unit).to_have_value("0")
        unit.select_option("1")
        with self.page.expect_response(lambda r: r.url.endswith("/api" + path) and r.request.method == "PUT" and r.ok):
            self.page.get_by_role("button", name="Save", exact=True).click()
        self.page.reload()
        expect(unit).to_have_value("1")
        unit.select_option(label="Use account distance unit")
        with self.page.expect_response(lambda r: r.url.endswith("/api" + path) and r.request.method == "PUT" and r.ok):
            self.page.get_by_role("button", name="Save", exact=True).click()
        saved = self.page.request.get("/api" + path, headers=headers).json()
        self.assertIsNone(saved["distanceUnit"])
        self.assertTrue(saved["isOwner"])
        self.assertEqual(saved["fillups"][0]["odoReading"], 1000)
        self.assertEqual(saved["fillups"][0]["distanceUnit"], 0)
        self.page.goto(path)
        expect(self.page.get_by_text("1000 Mi", exact=True)).to_be_visible()

        driver_email = "owner-actions-driver@example.test"
        driver_password = "owner-actions-password"
        response = self.page.request.post("/api/register", headers=headers, data={
            "email": driver_email, "name": "Shared driver", "password": driver_password, "role": 1,
        })
        self.assertEqual(response.status, 201, response.text())
        auth = self.page.request.post("/api/login", data={"email": driver_email, "password": driver_password})
        self.assertTrue(auth.ok, auth.text())
        driver_headers = {"Authorization": auth.json()["token"]}
        driver = self.page.request.get("/api/me", headers=driver_headers).json()
        shared = self.page.request.post("/api" + path + "/users/" + driver["id"], headers=headers)
        self.assertTrue(shared.ok, shared.text())
        self.assertFalse(self.page.request.get("/api" + path, headers=driver_headers).json()["isOwner"])
        self.page.get_by_text("Log out", exact=True).click()
        expect(self.page.locator('input[name="username"]')).to_be_visible()
        self.page.locator('input[name="username"]').fill(driver_email)
        self.page.locator('input[name="password"]').fill(driver_password)
        self.page.locator('button[type="submit"]').click()
        expect(self.page).to_have_url(BASE + "/")
        self.page.goto(path)
        expect(self.page.get_by_text("Owner actions - OWNER-001", exact=True)).to_be_visible()
        expect(self.page.get_by_role("link", name="Edit Vehicle", exact=True)).to_have_count(0)
        expect(self.page.get_by_role("button", name="Share vehicle", exact=True)).to_have_count(0)
        expect(self.page.get_by_role("button", name="Delete Vehicle", exact=True)).to_have_count(0)
        expect(self.page.get_by_role("link", name="Add Fillup", exact=True)).to_be_visible()
        expect(self.page.get_by_role("link", name="Bulk edit units", exact=True)).to_have_count(0)
        self.page.goto(path + "/bulk-units")
        expect(self.page).to_have_url(BASE + path)
        expect(self.page.get_by_role("link", name="Bulk edit units", exact=True)).to_have_count(0)


    def test_10_bulk_unit_editor(self):
        self.login()
        headers = {"X-Hammond-CSRF": "1"}
        me = self.page.request.get("/api/me", headers=headers).json()
        response = self.page.request.post("/api/vehicles", headers=headers, data={
            "nickname": "Bulk unit test", "registration": "BULK-001", "make": "Example",
            "model": "Truck", "fuelUnit": 1, "fuelType": 0, "distanceUnit": 0,
        })
        self.assertEqual(response.status, 201, response.text())
        vehicle = response.json()
        path = f"/vehicles/{vehicle['id']}"
        first, last = [], []
        for index, reading in enumerate([1000, 1300]):
            response = self.page.request.post("/api" + path + "/fillups", headers=headers, data={
                "vehicleId": vehicle["id"], "userId": me["id"],
                "date": f"2024-03-0{1 + index * 2}T12:00:00Z", "odoReading": reading,
                "fuelUnit": 1, "fuelQuantity": 10, "perUnitPrice": 3.5,
                "totalAmount": 35, "isTankFull": True, "distanceUnit": 0,
            })
            self.assertEqual(response.status, 201, response.text())
            (first if index == 0 else last).append(response.json())
        first, last = first[0], last[0]
        response = self.page.request.post("/api" + path + "/expenses", headers=headers, data={
            "vehicleId": vehicle["id"], "userId": me["id"], "date": "2024-03-02T12:00:00Z",
            "odoReading": 1150, "amount": 25, "expenseType": "Maintenance", "distanceUnit": 0,
        })
        self.assertEqual(response.status, 201, response.text())
        expense = response.json()

        # The price-per-unit label follows the entry's selected unit.
        self.page.goto(path + f"/fillup/{first['id']}/edit")
        fuel = self.page.locator('select:has(option:text-is("Imperial gallon"))')
        expect(fuel).to_have_value("1")
        expect(self.page.get_by_text("Price per Imp gal", exact=True)).to_be_visible()
        fuel.select_option("2")
        expect(self.page.get_by_text("Price per US Gal", exact=True)).to_be_visible()

        # Saving new defaults never modifies the history without explicit confirmation.
        self.page.goto(path)
        self.page.get_by_role("link", name="Edit Vehicle", exact=True).click()
        self.page.locator('select:has(option:text-is("Imperial gallon"))').select_option("2")
        self.page.locator('select:has(option:text-is("Use account distance unit"))').select_option("1")
        with self.page.expect_response(lambda r: r.url.endswith("/api" + path) and r.request.method == "PUT" and r.ok):
            self.page.get_by_role("button", name="Save", exact=True).click()
        saved = self.page.request.get("/api" + path, headers=headers).json()
        self.assertEqual(saved["distanceUnit"], 1)
        self.assertEqual(saved["fuelUnit"], 2)
        self.assertTrue(all(f["distanceUnit"] == 0 and f["fuelUnit"] == 1 for f in saved["fillups"]))
        expect(self.page.get_by_role("link", name="Correct historical fuel units for this change")).to_be_visible()
        self.page.get_by_role("link", name="Correct historical odometer units for this change").click()
        expect(self.page.locator("#bulk-kind")).to_have_value("odometer")
        expect(self.page.locator("#bulk-from")).to_have_value("0")
        expect(self.page.locator("#bulk-to")).to_have_value("1")

        def preview():
            with self.page.expect_response(lambda r: r.url.endswith("/bulk-units/preview") and r.ok):
                self.page.get_by_role("button", name="Preview changes", exact=True).click()

        def apply():
            self.page.locator("#bulk-confirm").check()
            with self.page.expect_response(lambda r: r.url.endswith("/bulk-units/apply") and r.ok):
                self.page.get_by_role("button", name="Apply selected changes").click()

        preview()
        expect(self.page.get_by_text("Matched 2 fillup(s) and 1 expense(s).", exact=True)).to_be_visible()
        expect(self.page.get_by_role("button", name="Apply selected changes")).to_be_disabled()
        # Preview is read-only and individual checkboxes restrict the write set.
        source = self.page.request.get("/api" + path + "/fillups/" + first["id"], headers=headers).json()
        self.assertEqual(source["odoReading"], 1000)
        self.page.get_by_role("checkbox", name="Select record fillup:" + last["id"]).uncheck()
        expect(self.page.get_by_test_id("bulk-selected-count")).to_have_text("Selected: 1 fillup(s), 1 expense(s).")
        apply()
        expect(self.page.get_by_text("Updated 1 fillup(s) and 1 expense(s).", exact=True)).to_be_visible()
        data = self.page.request.get("/api" + path, headers=headers).json()
        rows = {row["id"]: row for row in data["fillups"]}
        self.assertEqual((rows[first["id"]]["odoReading"], rows[first["id"]]["distanceUnit"]), (1609, 1))
        self.assertEqual((rows[last["id"]]["odoReading"], rows[last["id"]]["distanceUnit"]), (1300, 0))
        self.assertEqual((data["expenses"][0]["odoReading"], data["expenses"][0]["distanceUnit"]), (1851, 1))
        self.page.get_by_role("link", name="Back", exact=True).click()
        expect(self.page.get_by_text("1609 Km", exact=True)).to_be_visible()
        expect(self.page.get_by_text("1300 Mi", exact=True)).to_be_visible()
        self.page.get_by_role("link", name="Bulk edit units", exact=True).click()

        # Metadata-only fuel correction with a date filter, followed by
        # physical conversion of the remaining source-unit record.
        expect(self.page.locator("#bulk-kind")).to_have_value("fuel")
        self.page.locator("#bulk-mode").select_option("relabel")
        self.page.locator("#bulk-start").fill("2024-03-03")
        self.page.locator("#bulk-end").fill("2024-03-03")
        preview()
        expect(self.page.get_by_text("Matched 1 fillup(s) and 0 expense(s).", exact=True)).to_be_visible()
        apply()
        expect(self.page.get_by_text("Updated 1 fillup(s) and 0 expense(s).", exact=True)).to_be_visible()
        got = self.page.request.get("/api" + path + "/fillups/" + last["id"], headers=headers).json()
        self.assertEqual((got["fuelUnit"], got["fuelQuantity"], got["perUnitPrice"], got["totalAmount"]), (2, 10, 3.5, 35))
        self.page.locator("#bulk-mode").select_option("convert")
        self.page.locator("#bulk-start").fill("")
        self.page.locator("#bulk-end").fill("")
        preview()
        expect(self.page.get_by_text("Matched 1 fillup(s) and 0 expense(s).", exact=True)).to_be_visible()
        apply()
        expect(self.page.get_by_text("Updated 1 fillup(s) and 0 expense(s).", exact=True)).to_be_visible()
        got = self.page.request.get("/api" + path + "/fillups/" + first["id"], headers=headers).json()
        self.assertEqual(got["fuelUnit"], 2)
        self.assertAlmostEqual(got["fuelQuantity"], 10 * 4.54609 / 3.785411784, places=5)
        self.assertAlmostEqual(got["perUnitPrice"], 3.5 * 3.785411784 / 4.54609, places=5)
        self.assertEqual(got["totalAmount"], 35)
        self.assertEqual(got["odoReading"], 1609)
        # Re-previewing the same source unit must yield no rows.
        preview()
        expect(self.page.get_by_text("No matching records.", exact=True)).to_be_visible()


    def assert_no_page_overflow(self):
        self.page.wait_for_function(
            "() => document.documentElement.scrollWidth <= document.documentElement.clientWidth + 1"
        )

    def test_11_mobile_numeric_create_edit_and_receipt(self):
        self.page.set_viewport_size({"width": 390, "height": 844})
        self.login()
        headers = {"X-Hammond-CSRF": "1"}
        response = self.page.request.post("/api/vehicles", headers=headers, data={
            "nickname": "Mobile entry", "registration": "MOBILE-001", "make": "Example",
            "model": "Hatchback", "fuelUnit": 2, "fuelType": 0, "distanceUnit": 1,
        })
        self.assertEqual(response.status, 201, response.text())
        vehicle = response.json()
        path = f"/vehicles/{vehicle['id']}"

        # Use an actual uploaded receipt and the Quick Entries action, not
        # an API-only selection. The form must carry the selected receipt.
        image = base64.b64decode(
            "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jB9sAAAAASUVORK5CYII="
        )
        uploaded = self.page.request.post("/api/quickEntries", headers=headers, multipart={
            "file": {"name": "mobile-receipt.png", "mimeType": "image/png", "buffer": image},
        })
        self.assertEqual(uploaded.status, 201, uploaded.text())
        receipt = uploaded.json()
        self.page.goto("/quickEntries")
        preview = self.page.locator(f'[data-attachment-id="{receipt["attachmentId"]}"]')
        expect(preview.locator("img")).to_have_attribute("src", re.compile(r"^blob:"))
        add = self.page.locator(".card").filter(has=preview).get_by_role("link", name="Add Fillup", exact=True)
        expect(add).to_be_visible()
        self.assert_no_page_overflow()
        add.click()
        expect(self.page.get_by_role("heading", name="Create Fillup")).to_be_visible()
        reference = self.page.locator(f'select:has(option[value="{receipt["id"]}"])')
        expect(reference).to_have_value(receipt["id"])
        self.page.locator('select:has(option[value="' + vehicle["id"] + '"])').select_option(vehicle["id"])
        odo = self.page.locator("#fillup-odometer")
        qty = self.page.locator("#fillup-quantity")
        price = self.page.locator("#fillup-price")
        total = self.page.locator("#fillup-total")
        expect(odo).to_have_attribute("inputmode", "numeric")
        expect(odo).to_have_attribute("type", "number")
        expect(odo).to_have_attribute("step", "1")
        for control in [qty, price, total]:
            expect(control).to_have_attribute("inputmode", "decimal")
            self.assertTrue(control.evaluate("el => el.required"))
            self.assertGreaterEqual(control.bounding_box()["height"], 44)
        unit = self.page.locator('select:has(option:text-is("Mi"))')
        expect(unit).to_have_value("1")
        self.assert_no_page_overflow()
        # Empty, fractional and negative odometers must not submit.
        for reading in ["", "123.5", "-1"]:
            odo.fill(reading)
            self.assertFalse(odo.evaluate("el => el.checkValidity()"))
        odo.fill("12345")
        self.assertTrue(odo.evaluate("el => el.checkValidity()"))
        for invalid in ["", "12abc", "-2", "1,2.3", "0"]:
            qty.fill(invalid)
            self.assertFalse(qty.evaluate("el => el.checkValidity()"))
        qty.fill("12,3456")
        price.fill("3.259")
        expect(total).to_have_value(str(round(12.3456 * 3.259, 2)))
        total.fill("40,25")
        with self.page.expect_response(lambda r: r.url.endswith("/api" + path + "/fillups") and r.request.method == "POST" and r.ok) as saved:
            self.page.get_by_role("button", name="Save", exact=True).click()
        record = saved.value.json()
        self.assertEqual(record["odoReading"], 12345)
        self.assertEqual(record["distanceUnit"], 1)
        self.assertAlmostEqual(record["fuelQuantity"], 12.3456, places=4)
        self.assertAlmostEqual(record["perUnitPrice"], 3.259, places=4)
        self.assertAlmostEqual(record["totalAmount"], 40.25, places=4)
        expect(self.page.get_by_role("button", name="Save", exact=True)).to_be_enabled()
        self.assertIsNotNone(self.page.request.get("/api/quickEntries/" + receipt["id"], headers=headers).json()["processDate"])

        # Edit using the actual history link, and preserve recorded
        # precision and manually supplied total while loading the record.
        self.page.goto(path)
        expect(self.page.get_by_text("12345 Km", exact=True)).to_be_visible()
        self.assert_no_page_overflow()
        self.page.get_by_role("link", name="Edit Fillup", exact=True).click()
        expect(self.page).to_have_url(BASE + path + "/fillup/" + record["id"] + "/edit")
        expect(qty).to_have_value("12.3456")
        expect(price).to_have_value("3.259")
        expect(total).to_have_value("40.25")
        self.page.locator('select:has(option:text-is("Imperial gallon"))').select_option("0")
        with self.page.expect_response(lambda r: r.url.endswith("/api" + path + "/fillups/" + record["id"]) and r.request.method == "PUT" and r.ok):
            self.page.get_by_role("button", name="Save", exact=True).click()
        self.page.reload()
        expect(total).to_have_value("40.25")
        expect(self.page.locator('select:has(option:text-is("Imperial gallon"))')).to_have_value("0")

        self.page.goto(path)
        self.page.get_by_role("link", name="Add Expense", exact=True).click()
        expect(self.page.get_by_role("heading", name="Create Expense")).to_be_visible()
        amount = self.page.locator("#expense-amount")
        expense_odo = self.page.locator("#expense-odometer")
        expect(amount).to_have_attribute("inputmode", "decimal")
        expect(expense_odo).to_have_attribute("inputmode", "numeric")
        self.page.get_by_label("Expense Type", exact=False).fill("Mobile service")
        amount.fill("12,3456")
        expense_odo.fill("12400")
        with self.page.expect_response(lambda r: r.url.endswith("/api" + path + "/expenses") and r.request.method == "POST" and r.ok) as saved:
            self.page.get_by_role("button", name="Save", exact=True).click()
        expense = saved.value.json()
        self.assertAlmostEqual(expense["amount"], 12.3456, places=4)
        self.page.goto(path)
        expect(self.page.get_by_text("Mobile service", exact=True)).to_be_visible()
        self.page.get_by_role("link", name="Edit Expense", exact=True).click()
        expect(self.page).to_have_url(BASE + path + "/expense/" + expense["id"] + "/edit")
        expect(amount).to_have_value("12.3456")
        amount.fill("0")
        expense_odo.fill("0")
        with self.page.expect_response(lambda r: r.url.endswith("/api" + path + "/expenses/" + expense["id"]) and r.request.method == "PUT" and r.ok):
            self.page.get_by_role("button", name="Save", exact=True).click()
        self.page.reload()
        expect(amount).to_have_value("0")
        expect(expense_odo).to_have_value("0")

        # Exercise the actual routes at a narrow phone width, wider phone
        # width and landscape, including the chart and bulk editor.
        for width, height in [(320, 700), (430, 932), (740, 390)]:
            self.page.set_viewport_size({"width": width, "height": height})
            for route, selector in [
                ("/", ".home-vehicles"),
                (path, ".vehicle-actions"),
                (path + "/fillup", "#fillup-odometer"),
                (path + "/expense", "#expense-amount"),
                (path + "/edit", "#vehicle-engine-size"),
                (path + "/bulk-units", "#bulk-kind"),
                ("/quickEntries", ".card"),
            ]:
                self.page.goto(route)
                expect(self.page.locator(selector).first).to_be_visible()
                self.assert_no_page_overflow()

    def test_12_weighted_economy_and_full_tank_preview(self):
        self.page.set_viewport_size({"width": 390, "height": 844})
        self.login()
        headers = {"X-Hammond-CSRF": "1"}
        user = self.page.request.get("/api/me", headers=headers).json()
        settings = {k: user[k] for k in ("currency", "distanceUnit", "dateFormat", "fuelEconomyFormat")}
        response = self.page.request.post("/api/me/settings", headers=headers, data={**settings, "fuelEconomyFormat": "mpg"})
        self.assertTrue(response.ok, response.text())
        try:
            response = self.page.request.post("/api/vehicles", headers=headers, data={
                "nickname": "Economy test", "registration": "ECON-001", "make": "Example",
                "model": "Hatchback", "fuelUnit": 2, "fuelType": 0, "distanceUnit": 0,
            })
            self.assertEqual(response.status, 201, response.text())
            vehicle = response.json()
            path = f"/vehicles/{vehicle['id']}"
            # 20 MPG then 60 MPG: arithmetic average would be 40 MPG.
            # A trailing partial fill must not enter the all-time average.
            records = []
            for day, odo, quantity, full in [(1, 10000, 10, True), (2, 10150, 5, False),
                                             (3, 10300, 10, True), (4, 10600, 5, True),
                                             (5, 10700, 1, False)]:
                response = self.page.request.post("/api" + path + "/fillups", headers=headers, data={
                    "vehicleId": vehicle["id"], "userId": user["id"],
                    "date": f"2024-04-0{day}T12:00:00Z", "odoReading": odo,
                    "fuelUnit": 2, "fuelQuantity": quantity, "perUnitPrice": 4,
                    "totalAmount": quantity * 4, "isTankFull": full, "distanceUnit": 0,
                })
                self.assertEqual(response.status, 201, response.text())
                records.append(response.json())
            self.page.goto(path)
            average = self.page.get_by_test_id("average-fuel-economy-value")
            expect(average).to_have_text("30.0 MPG (US)")
            grid = self.page.locator(".vehicle-summary-grid")
            expect(grid).to_have_count(1)
            cells = grid.locator(".level-item")
            expect(cells).to_have_count(8)
            expect(cells.nth(7).get_by_test_id("average-fuel-economy-value")).to_have_text("30.0 MPG (US)")
            for width, columns in [(320, 2), (390, 2), (1024, 4), (1440, 8)]:
                self.page.set_viewport_size({"width": width, "height": 844})
                self.page.wait_for_function(
                    "(columns) => getComputedStyle(document.querySelector('.vehicle-summary-grid')).gridTemplateColumns.split(' ').length === columns",
                    arg=columns,
                )
                self.assert_no_page_overflow()
            self.page.set_viewport_size({"width": 390, "height": 844})
            self.page.locator('select:has(option[value="mpg"])').select_option("litre_100km")
            expect(average).to_have_text("30.0 MPG (US)")
            self.assert_no_page_overflow()
            self.page.get_by_role("link", name="Add Fillup", exact=True).click()
            odo = self.page.locator("#fillup-odometer")
            qty = self.page.locator("#fillup-quantity")
            full = self.page.get_by_text("Did you get a full tank?", exact=True)
            missed = self.page.get_by_text("Did you miss the fillup entry before this one?", exact=True)
            box = self.page.get_by_test_id("fillup-fuel-economy")
            value = self.page.get_by_test_id("fillup-fuel-economy-value")
            # Wait for the existing odometer refresh before entering the draft.
            expect(odo).to_have_value("10700")
            odo.fill("10900")
            qty.fill("9")
            expect(value).to_have_text("30.0 MPG (US)")
            qty.fill("14")
            expect(value).to_have_text("20.0 MPG (US)")
            full.click()
            expect(box).to_have_count(0)
            full.click()
            expect(value).to_have_text("20.0 MPG (US)")
            missed.click()
            expect(box).to_have_count(0)
            missed.click()
            expect(value).to_have_text("20.0 MPG (US)")
            odo.fill("100")
            expect(value).to_have_count(0)
            expect(box.get_by_text("Requires a valid full-to-full interval and fuel quantity.")).to_be_visible()
            self.assert_no_page_overflow()
            history = self.page.request.get("/api" + path + "/fillups", headers=headers).json()
            self.assertEqual(len(history), 5)

            # An existing fillup is replaced in the calculation, even
            # when later records have already been logged.
            self.page.goto(path + "/fillup/" + records[2]["id"] + "/edit")
            expect(value).to_have_text("20.0 MPG (US)")
            qty.fill("15")
            expect(value).to_have_text("15.0 MPG (US)")
            self.assert_no_page_overflow()
        finally:
            self.page.request.post("/api/me/settings", headers=headers, data=settings)


    def test_13_revoked_browser_session_and_no_query_tokens(self):
        self.login()
        self.assertIsNone(self.page.evaluate("localStorage.getItem('auth.currentUser')"))
        cookies = {c["name"]: c for c in self.context.cookies()}
        access = cookies["hammond_access"]
        refresh = cookies["hammond_refresh"]
        for cookie in [access, refresh]:
            self.assertTrue(cookie["httpOnly"])
            self.assertEqual(cookie["sameSite"], "Lax")
            self.assertNotIn(cookie["name"], self.page.evaluate("document.cookie"))
        self.assertTrue(access["value"].startswith("ha_"))
        self.assertTrue(refresh["value"].startswith("hr_"))
        self.assertEqual(self.page.request.post("/api/settings", data={"currency": "USD", "distanceUnit": 0}).status, 403)
        self.assertEqual(self.page.request.get("/api/me", headers={"Authorization": refresh["value"]}).status, 401)
        # Use a separate cookie-free API context to test query-token rejection.
        anon = self.playwright.request.new_context(base_url=BASE)
        self.addCleanup(anon.dispose)
        self.assertEqual(anon.get("/api/me?access_token=" + access["value"]).status, 401)
        self.assertEqual(anon.get("/api/assets/missing.txt").status, 404)
        config = anon.get("/api/auth/oidc/config").json()
        self.assertFalse(config["enabled"])
        self.page.reload()
        expect(self.page.get_by_text("Your Vehicles", exact=True)).to_be_visible()
        self.page.goto("/quickEntries")
        for image in self.page.locator(".attachment-image img").all():
            expect(image).to_have_attribute("src", re.compile(r"^blob:"))
        with self.page.expect_response(lambda r: r.url.endswith("/api/auth/browser/logout") and r.status == 204):
            self.page.get_by_text("Log out", exact=True).click()
        expect(self.page.locator('input[name="username"]')).to_be_visible()
        self.assertEqual(self.page.get_by_role("button", name="Sign in with Authelia").count(), 0)
        self.assertIsNone(self.page.evaluate("localStorage.getItem('auth.currentUser')"))
        self.assertNotIn("hammond_access", {c["name"] for c in self.context.cookies()})
        self.assertNotIn("hammond_refresh", {c["name"] for c in self.context.cookies()})
        self.assertEqual(anon.get("/api/me", headers={"Authorization": access["value"]}).status, 401)
        self.assertEqual(anon.post("/api/refresh", data={"refreshToken": refresh["value"]}).status, 401)


if __name__ == "__main__":
    unittest.main(verbosity=2)
