"""Stepped load test for document-service.

Adds STEP_USERS users every STEP_SECONDS until MAX_USERS, so latency and errors can be
read per load level. Each user sends requests back to back with no think time, so this
measures capacity, not realistic user behaviour.

    locust -f loadtest/locustfile.py --host http://localhost:8080

Set LOAD_SHAPE=manual to choose users and spawn rate in the web UI instead.
"""

import os
import random

from locust import FastHttpUser, LoadTestShape, constant, task

PNG_SIGNATURE = b"\x89PNG\r\n\x1a\n"
PDF_SIGNATURE = b"%PDF-"


class DocumentUser(FastHttpUser):
    wait_time = constant(0)

    @task
    def get_document(self):
        doc_id = random.randint(1, 1_000_000)
        # name groups every id under one row in the statistics.
        with self.client.get(f"/{doc_id}", name="/{id}", catch_response=True) as resp:
            if resp.status_code != 200:
                resp.failure(f"HTTP {resp.status_code}")
                return
            content_type = resp.headers.get("Content-Type", "")
            body = resp.content or b""
            if content_type == "image/png" and body.startswith(PNG_SIGNATURE):
                resp.success()
            elif content_type == "application/pdf" and body.startswith(PDF_SIGNATURE):
                resp.success()
            else:
                resp.failure(f"body does not match Content-Type {content_type!r}")


if os.getenv("LOAD_SHAPE", "step") == "step":

    class StepLoad(LoadTestShape):
        step_users = int(os.getenv("STEP_USERS", "50"))
        step_seconds = int(os.getenv("STEP_SECONDS", "30"))
        max_users = int(os.getenv("MAX_USERS", "500"))

        def tick(self):
            step = int(self.get_run_time() // self.step_seconds) + 1
            users = step * self.step_users
            if users > self.max_users:
                return None  # stop the test
            # Spawn rate equals the step size, so each step is reached in about a second.
            return users, self.step_users
