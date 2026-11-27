"""Fetch immutable XLSX files from the NIA listings into a local cache."""

import argparse
from datetime import datetime, timezone
from hashlib import sha256
from html.parser import HTMLParser
import json
import os
from pathlib import Path
import re
import subprocess
import sys
from tempfile import NamedTemporaryFile
import time
from urllib.error import HTTPError, URLError
from urllib.parse import urljoin, urlsplit
from urllib.request import HTTPRedirectHandler, Request, build_opener
from urllib.robotparser import RobotFileParser
from zipfile import BadZipFile, ZipFile


ORIGIN = "https://www.nia.gov.np"
LISTING = f"{ORIGIN}/insurance-industry-data"
AGENT = "BimaLens/1.0 (public insurance statistics research)"
TITLE_PREFIX = "Monthly life & micro life insurance business:"
FILE_PATH = re.compile(r"/Admin/images/InsurerStatistics/Files/[A-Za-z0-9_.-]+\.xlsx", re.I)
MAX_DOWNLOAD = 20 * 1024 * 1024


def official_workbook(url):
    parts = urlsplit(url)
    return (
        parts.scheme == "https"
        and parts.netloc in {"www.nia.gov.np", "nia.gov.np"}
        and not parts.query
        and not parts.fragment
        and FILE_PATH.fullmatch(parts.path) is not None
    )


class ListingParser(HTMLParser):
    def __init__(self):
        super().__init__()
        self.links = {}
        self.title_parts = []
        self.title = ""
        self.reading_title = False

    def handle_starttag(self, tag, attrs):
        attrs = dict(attrs)
        if tag == "span" and (attrs.get("class") or "").strip() == "text-primary-main":
            self.title_parts.clear()
            self.title = ""
            self.reading_title = True
        if tag == "a" and self.title.startswith(TITLE_PREFIX):
            url = urljoin(LISTING, attrs.get("href") or "")
            if official_workbook(url):
                self.links.setdefault(url, self.title)

    def handle_data(self, data):
        if self.reading_title:
            self.title_parts.append(data)

    def handle_endtag(self, tag):
        if tag == "span" and self.reading_title:
            self.title = " ".join("".join(self.title_parts).split())
            self.reading_title = False
        if tag == "tr":
            self.title = ""


def discover_links(html):
    parser = ListingParser()
    parser.feed(html)
    return parser.links


class NoRedirect(HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


def download(url):
    try:
        with build_opener(NoRedirect()).open(Request(url, headers={"User-Agent": AGENT}), timeout=25) as response:
            data = response.read(MAX_DOWNLOAD + 1)
            status, content_type = response.status, response.headers.get_content_type()
    except (URLError, TimeoutError) as error:
        if sys.platform != "win32" or isinstance(error, HTTPError):
            raise
        # PowerShell uses the Windows certificate store. URLs and destination
        # are passed through the environment, with standard TLS validation.
        with NamedTemporaryFile(delete=False) as temporary:
            path = Path(temporary.name)
        try:
            env = {**os.environ, "BIMALENS_DOWNLOAD_URL": url, "BIMALENS_DOWNLOAD_PATH": str(path),
                   "BIMALENS_DOWNLOAD_AGENT": AGENT}
            result = subprocess.run(
                [
                    "powershell.exe", "-NoProfile", "-NonInteractive", "-Command",
                    """
                    $ErrorActionPreference = 'Stop'
                    $argsMap = @{
                        Uri = $env:BIMALENS_DOWNLOAD_URL
                        UserAgent = $env:BIMALENS_DOWNLOAD_AGENT
                        UseBasicParsing = $true
                        TimeoutSec = 25
                        MaximumRedirection = 0
                        OutFile = $env:BIMALENS_DOWNLOAD_PATH
                        PassThru = $true
                    }
                    $r = Invoke-WebRequest @argsMap
                    @{status=[int]$r.StatusCode; type=([string[]]$r.Headers['Content-Type'])[0]} |
                      ConvertTo-Json -Compress
                    """,
                ],
                env=env, capture_output=True, text=True, check=True, timeout=35,
            )
            metadata = json.loads(result.stdout)
            with path.open("rb") as saved:
                data = saved.read(MAX_DOWNLOAD + 1)
            status, content_type = metadata["status"], metadata["type"]
        finally:
            path.unlink(missing_ok=True)
    if status != 200 or len(data) > MAX_DOWNLOAD:
        raise ValueError(f"{url}: unexpected HTTP status or body exceeds {MAX_DOWNLOAD} bytes")
    return data, content_type


def validate_xlsx(path):
    with path.open("rb") as source:
        if source.read(4) != b"PK\x03\x04":
            raise ValueError(f"{path.name}: XLSX ZIP signature missing")
    try:
        with ZipFile(path) as archive:
            if not {"[Content_Types].xml", "xl/workbook.xml"} <= set(archive.namelist()):
                raise ValueError(f"{path.name}: Excel workbook parts missing")
            if sum(entry.file_size for entry in archive.infolist()) > MAX_DOWNLOAD:
                raise ValueError(f"{path.name}: Excel workbook exceeds expanded size limit")
    except BadZipFile as error:
        raise ValueError(f"{path.name}: invalid XLSX ZIP archive") from error


def write_json(path, data):
    path.parent.mkdir(parents=True, exist_ok=True)
    with NamedTemporaryFile(mode="w", encoding="utf-8", newline="\n", dir=path.parent, delete=False) as temporary:
        name = Path(temporary.name)
        json.dump(data, temporary, ensure_ascii=False, indent=2)
        temporary.write("\n")
    try:
        name.replace(path)
    finally:
        name.unlink(missing_ok=True)


def fetch(manifest, output):
    output.mkdir(parents=True, exist_ok=True)
    prior_reports = {}
    prior_manifest = output / "manifest.json"
    if prior_manifest.exists():
        saved = json.loads(prior_manifest.read_text(encoding="utf-8-sig"))
        for prior in saved.get("reports", []):
            identity = (prior.get("sha256"), prior.get("source_url"), prior.get("filename"))
            prior_reports[identity] = prior
    robots_body, _ = download(f"{ORIGIN}/robots.txt")
    rules = RobotFileParser()
    rules.parse(robots_body.decode("utf-8-sig").splitlines())
    if not rules.can_fetch(AGENT, LISTING):
        raise ValueError(f"robots.txt disallows {LISTING}")
    delay = max(1, rules.crawl_delay(AGENT) or 0)
    time.sleep(delay)
    listing, _ = download(LISTING)
    entries = discover_links(listing.decode("utf-8-sig"))
    result = []
    for report in manifest["reports"]:
        url = report["source_url"]
        path = output / report["filename"]
        if (
            not official_workbook(url)
            or urlsplit(url).path.rsplit("/", 1)[-1] != path.name
            or path.parent != output
            or path.suffix.lower() != ".xlsx"
        ):
            raise ValueError(f"{url}: unexpected workbook URL or filename")
        if path.exists():
            if sha256(path.read_bytes()).hexdigest() != report["sha256"]:
                raise ValueError(f"{path}: cached file hash differs from the manifest")
            validate_xlsx(path)
            cached = dict(report)
            identity = (report["sha256"], url, report["filename"])
            prior = prior_reports.get(identity)
            if prior is not None:
                retrieved = datetime.fromisoformat(prior["retrieved_at"].replace("Z", "+00:00"))
                if retrieved.tzinfo is None or prior.get("byte_size", path.stat().st_size) != path.stat().st_size:
                    raise ValueError(f"{path}: invalid cached acquisition metadata")
                # Preserve the actual acquisition event while accepting newly
                # reviewed titles, versions and quality notes from the input.
                for field in ("retrieved_at", "http_status", "byte_size", "content_type"):
                    if field in prior:
                        cached[field] = prior[field]
            result.append(cached)
            print(f"Cached {path.name}")
            continue

        if entries.get(url) != report["report_title"] or not rules.can_fetch(AGENT, url):
            raise ValueError(f"{url}: report missing from the current official listing or blocked by robots.txt. Use an existing official file with the offline importer.")
        time.sleep(delay)
        data, content_type = download(url)
        if sha256(data).hexdigest() != report["sha256"]:
            raise ValueError(f"{url}: downloaded file hash differs from the manifest. Check for an official revision.")
        with NamedTemporaryFile(dir=output, delete=False) as temporary:
            temporary.write(data)
            temporary_path = Path(temporary.name)
        try:
            validate_xlsx(temporary_path)
            temporary_path.replace(path)
        finally:
            temporary_path.unlink(missing_ok=True)
        result.append({
            **report,
            "byte_size": len(data),
            "content_type": content_type,
            "http_status": 200,
            "retrieved_at": datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ"),
        })
        print(f"Downloaded {path.name}")

    write_json(output / "manifest.json", {"schema_version": 1, "reports": result})


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--manifest", type=Path, default=Path("docs/source-manifest.json"))
    parser.add_argument("--output", type=Path, default=Path("data/raw"))
    args = parser.parse_args()
    try:
        manifest = json.loads(args.manifest.read_text(encoding="utf-8-sig"))
        fetch(manifest, args.output)
    except (OSError, ValueError, KeyError, subprocess.SubprocessError) as error:
        parser.exit(1, f"Fetch failed: {error}\n")


if __name__ == "__main__":
    main()
