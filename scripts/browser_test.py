"""Real browser regression tests against the production image after scripts/smoke.py.

Usage: python scripts/browser_test.py http://127.0.0.1:3000
All accounts and records must come from the smoke test, never production.
"""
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
        # Route and form availability at phone size. Chart bounds are tracked in #4.
        self.page.get_by_text("CI sedan - CI-001", exact=True).click()
        self.page.get_by_role("link", name="Add Fillup", exact=True).click()
        expect(self.page.get_by_text("Create Fillup", exact=True).first).to_be_visible()
        expect(self.page.locator('input[type="number"]').first).to_be_visible()


    def test_05_mileage_chart_resize_and_filters(self):
        self.login()
        # The original smoke fixture contains only one economy observation.
        # Add a third fillup so this test can detect reversed rendered axes.
        token = self.page.evaluate("JSON.parse(localStorage.getItem('auth.currentUser')).token")
        headers = {"Authorization": token}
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


if __name__ == "__main__":
    unittest.main(verbosity=2)
