import sys, os, json, tempfile, shutil
import yt_dlp
from yt_dlp.extractor.instagram import InstagramIE

def get_cookies_file():
    candidates = [
        os.getenv("YTDLP_COOKIES"),
        "caipirinha/cookies.txt",
        "cookies.txt",
        "/home/ubuntu/caipirinha/cookies.txt",
    ]
    for c in candidates:
        if c and os.path.isfile(c):
            return c
    return None

def extract_media(url):
    cookie_file = get_cookies_file()
    tmp_cookie = None
    ydl_opts = {
        "quiet": True,
        "no_warnings": True,
        "extract_flat": False,
    }
    if cookie_file:
        # Copy cookies to a temp file so yt_dlp never overwrites master cookies.txt
        fd, tmp_cookie = tempfile.mkstemp(prefix="caipi_ig_cookies_", suffix=".txt")
        os.close(fd)
        shutil.copy2(cookie_file, tmp_cookie)
        ydl_opts["cookiefile"] = tmp_cookie

    try:
        with yt_dlp.YoutubeDL(ydl_opts) as ydl:
            ie = InstagramIE(ydl)
            info = ie.extract(url)

            # Handle carousel/playlist
            if info.get("entries"):
                entries = [e for e in info["entries"] if e]
                if entries:
                    info = entries[0]

            formats = info.get("formats", [])

            # 1. Prefer progressive (non-DASH) MP4 with both video+audio (including Instagram formats
            #    where vcodec/acodec are None/"unknown" — those are progressive H.264+AAC MP4s).
            progressive = [
                f for f in formats
                if f.get("url")
                and f.get("ext") == "mp4"
                and not str(f.get("format_id", "")).startswith("dash-")
                and f.get("vcodec") != "none"
                and f.get("acodec") != "none"
            ]
            if progressive:
                # Prefer explicit H.264 (avc1) or unknown progressive over VP9/AV1, then highest res
                def prog_key(f):
                    vc = str(f.get("vcodec") or "").lower()
                    is_h264 = 2 if ("avc" in vc or "h264" in vc) else (1 if vc in ("", "none", "unknown") else 0)
                    return (is_h264, (f.get("height") or 0) * (f.get("width") or 0), f.get("tbr") or 0)
                progressive.sort(key=prog_key, reverse=True)
                return {"is_video": True, "url": progressive[0]["url"]}

            # 2. If only DASH video-only streams exist (no progressive MP4), let yt-dlp merge
            #    video+audio properly instead of returning a silent VP9 DASH stream!
            has_dash_video = any(
                f.get("url") and f.get("vcodec") not in (None, "none")
                for f in formats
            )
            if has_dash_video:
                return None

            if info.get("url") and (info.get("ext") in ["mp4", "mkv", "webm"] or "video" in str(info.get("ext", ""))):
                return {"is_video": True, "url": info["url"]}

            # 3. Photo / image post: highest resolution thumbnail
            thumbs = info.get("thumbnails", [])
            if thumbs:
                thumbs.sort(key=lambda x: (x.get("width", 0) or 0) * (x.get("height", 0) or 0), reverse=True)
                best_thumb = thumbs[0].get("url")
                if best_thumb:
                    return {"is_video": False, "url": best_thumb}

            if info.get("thumbnail"):
                return {"is_video": False, "url": info["thumbnail"]}

            return None
    finally:
        if tmp_cookie and os.path.exists(tmp_cookie):
            try:
                os.remove(tmp_cookie)
            except OSError:
                pass

def main():
    if len(sys.argv) < 2:
        sys.exit(1)
    url = sys.argv[1]
    try:
        res = extract_media(url)
        if not res:
            sys.stderr.write("nenhuma mídia direta encontrada (delegar para yt-dlp)")
            sys.exit(2)
        print(json.dumps(res))
    except Exception as e:
        sys.stderr.write(str(e))
        sys.exit(2)

if __name__ == "__main__":
    main()
