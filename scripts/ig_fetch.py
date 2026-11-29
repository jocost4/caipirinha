import sys, os, json, re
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
    ydl_opts = {
        "quiet": True,
        "no_warnings": True,
        "extract_flat": False,
    }
    if cookie_file:
        ydl_opts["cookiefile"] = cookie_file

    with yt_dlp.YoutubeDL(ydl_opts) as ydl:
        ie = InstagramIE(ydl)
        info = ie.extract(url)

        # Handle carousel/playlist
        if info.get("entries"):
            entries = [e for e in info["entries"] if e]
            if entries:
                info = entries[0]

        # Check for video: prefer combined video+audio (progressive MP4) at highest resolution
        formats = info.get("formats", [])
        muxed = [
            f for f in formats
            if f.get("url") and f.get("vcodec") not in (None, "none") and f.get("acodec") not in (None, "none")
        ]
        if muxed:
            muxed.sort(key=lambda f: ((f.get("height") or 0) * (f.get("width") or 0), f.get("tbr") or 0), reverse=True)
            return {"is_video": True, "url": muxed[0]["url"]}

        video_only = [
            f for f in formats
            if f.get("url") and f.get("vcodec") not in (None, "none")
        ]
        if video_only:
            video_only.sort(key=lambda f: ((f.get("height") or 0) * (f.get("width") or 0), f.get("tbr") or 0), reverse=True)
            return {"is_video": True, "url": video_only[0]["url"]}

        if info.get("url") and (info.get("ext") in ["mp4", "mkv", "webm"] or "video" in info.get("ext", "")):
            return {"is_video": True, "url": info["url"]}

        # Check for image/thumbnails (highest resolution first)
        thumbs = info.get("thumbnails", [])
        if thumbs:
            thumbs.sort(key=lambda x: (x.get("width", 0) or 0) * (x.get("height", 0) or 0), reverse=True)
            best_thumb = thumbs[0].get("url")
            if best_thumb:
                return {"is_video": False, "url": best_thumb}

        if info.get("thumbnail"):
            return {"is_video": False, "url": info["thumbnail"]}

        return None

def main():
    if len(sys.argv) < 2:
        sys.exit(1)
    url = sys.argv[1]
    try:
        res = extract_media(url)
        if not res:
            sys.stderr.write("nenhuma mídia encontrada para este post")
            sys.exit(2)
        print(json.dumps(res))
    except Exception as e:
        sys.stderr.write(str(e))
        sys.exit(2)

if __name__ == "__main__":
    main()
