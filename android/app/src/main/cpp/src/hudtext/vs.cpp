// Port of internal/hudtext/vs.go. Both opening and death swap use scene=vs and
// the same bottom account line; neither is battle/round-opening evidence.
#include <algorithm>
#include <cmath>
#include <map>
#include <string>
#include <vector>

#include "nt/hudtext.h"

namespace nt::hudtext {

namespace {

// Standard VS footer: the account line both the three-ninja opening and the
// one-ninja death swap use.
constexpr std::array<std::array<double, 4>, 2> kStandardBoxes{{{.11, .905, .08, .05}, {.828, .905, .085, .05}}};

// 3v3 team VS. Measured on a 2560x1440 client: the left account spans
// 123-435px and the right one 2141-2500px of the width, so both strips must
// reach further out than the standard footer. Each box stops just short of the
// rank badge (left 87-96px, right past 2500px) and the loading percentage
// (477-641px), because a stray glyph from either turns the account into a
// longer string the matcher must reject.
constexpr std::array<std::array<double, 4>, 2> kTeam3Boxes{{{.045, .912, .129, .038}, {.833, .912, .1364, .038}}};

}  // namespace

bool VSNameRegions(const detect::ContentArea& area, const Rect& bounds, std::array<Rect, 2>& out) {
    return VSNameRegionsFor(kStandardBoxes, area, bounds, out);
}

bool VSNameRegionsTeam3(const detect::ContentArea& area, const Rect& bounds, std::array<Rect, 2>& out) {
    return VSNameRegionsFor(kTeam3Boxes, area, bounds, out);
}

bool VSNameRegionsFor(const std::array<std::array<double, 4>, 2>& boxes, const detect::ContentArea& area,
                      const Rect& bounds, std::array<Rect, 2>& out) {
    out = {};
    const double scale = area.HUDScale(960, 540);
    for (size_t i = 0; i < 2; ++i) {
        const auto& r = boxes[i];
        const int x0 = area.MapHUDNormalized(r[0], 0, i == 1, 960, 540).X;
        const int x1 = area.MapHUDNormalized(r[0] + r[2], 0, i == 1, 960, 540).X;
        const int bottom = area.Y + area.H;
        const int y0 = bottom - static_cast<int>(std::round((1 - r[1]) * 540 * scale));
        const int y1 = bottom - static_cast<int>(std::round((1 - r[1] - r[3]) * 540 * scale));
        out[i] = MakeRect(x0, y0, x1, y1).Intersect(bounds);
        if (out[i].Dx() < 16 || out[i].Dy() < 8) return false;
    }
    return true;
}

// A footer has no account parentheses. Only complete configured names count:
// never a prefix, fuzzy decoration, rank, percentage or an unknown opponent.
std::string FooterAccount(const std::array<std::string, variants>& raw, const std::vector<std::string>& names) {
    std::map<std::string, int> votes;
    for (const auto& text : raw) {
        const std::string value = Compact(text, false); // remove OCR word spacing ONLY
        if (!value.empty() && std::find(names.begin(), names.end(), value) != names.end() && ++votes[value] >= 2)
            return value;
    }
    return "";
}

// kMaxAccountRunes is the game's account-name limit. A longer candidate is a
// rank or title, never an account.
constexpr size_t kMaxAccountRunes = 6;

// Split a UTF-8 string into code points so a name's length and glyph
// differences are counted in characters, not bytes.
std::vector<std::string> Utf8Runes(const std::string& s) {
    std::vector<std::string> out;
    for (size_t i = 0; i < s.size();) {
        const unsigned char c = static_cast<unsigned char>(s[i]);
        size_t n = 1;
        if ((c & 0x80) == 0) n = 1;
        else if ((c & 0xE0) == 0xC0) n = 2;
        else if ((c & 0xF0) == 0xE0) n = 3;
        else if ((c & 0xF8) == 0xF0) n = 4;
        if (i + n > s.size()) n = 1;
        out.push_back(s.substr(i, n));
        i += n;
    }
    return out;
}

bool IsDigitOrPercent(const std::string& r) {
    if (r.size() == 1) return (r[0] >= '0' && r[0] <= '9') || r[0] == '%';
    // U+FF05 FULLWIDTH PERCENT SIGN
    return r.size() == 3 && static_cast<unsigned char>(r[0]) == 0xEF && static_cast<unsigned char>(r[1]) == 0xBC &&
           static_cast<unsigned char>(r[2]) == 0x85;
}

// LooseAccountRead reports whether text holds name as a complete account, and
// returns the runes actually read for it. Two shapes are accepted:
//   - the whole strip is the name, or differs from it by one glyph (a single
//     OCR misread, e.g. 耍 -> 雯);
//   - the strip is the name plus a trailing rank badge or a leading loading
//     percentage, both purely numeric.
//
// A name embedded in a longer string of characters is rejected, so
// "柳贯一亦贯一号" is not the account "柳贯一亦贯一".
bool LooseAccountRead(const std::string& text, const std::string& name, std::string& read) {
    const auto nameRunes = Utf8Runes(name);
    if (nameRunes.empty() || nameRunes.size() > kMaxAccountRunes) return false;
    const auto textRunes = Utf8Runes(text);
    if (textRunes.size() == nameRunes.size()) {
        size_t diff = 0;
        for (size_t i = 0; i < nameRunes.size(); ++i)
            if (textRunes[i] != nameRunes[i]) ++diff;
        if (diff > 1) return false;
        read = text;
        return true;
    }
    // Extra runes are only allowed as a leading loading percentage or a
    // trailing rank badge, both purely numeric.
    size_t start = 0, end = textRunes.size();
    while (start < end && IsDigitOrPercent(textRunes[start])) ++start;
    while (end > start && IsDigitOrPercent(textRunes[end - 1])) --end;
    if (end - start != nameRunes.size()) return false;
    for (size_t i = 0; i < nameRunes.size(); ++i)
        if (textRunes[start + i] != nameRunes[i]) return false;
    read.clear();
    for (size_t i = start; i < end; ++i) read += textRunes[i];
    return true;
}

// FooterAccountLooseText is the 3v3 team footer fallback. A wide strip can
// carry a rank badge or loading percentage beside the account, and OCR can
// misread one glyph, so an exact whole-strip match would reject names that are
// visibly present. It returns the configured name and the text actually read,
// because glyph evidence must come from what was read.
bool FooterAccountLooseText(const std::array<std::string, variants>& raw, const std::vector<std::string>& names,
                            std::string& account, std::string& read) {
    for (const auto& name : names) {
        int votes = 0;
        std::string lastRead;
        for (const auto& text : raw) {
            const std::string value = Compact(text, false);
            if (value.empty()) continue;
            std::string candidate;
            if (!LooseAccountRead(value, name, candidate)) continue;
            ++votes;
            lastRead = candidate;
        }
        if (votes >= 2) {
            account = name;
            read = lastRead;
            return true;
        }
    }
    return false;
}

SideDecision DecideFooterSide(const std::array<std::string, 2>& accounts, const std::vector<std::string>& names) {
    bool mine[2]{};
    for (size_t i = 0; i < 2; ++i)
        mine[i] = !accounts[i].empty() && std::find(names.begin(), names.end(), accounts[i]) != names.end();
    SideDecision d;
    if (mine[0] != mine[1]) {
        d.side = mine[0] ? 0 : 1;
        d.player = accounts[static_cast<size_t>(d.side)];
        d.how = "VS full account";
    }
    return d;
}

bool ReadFooterAccounts(const ocr::Recognizer& recognizer, const std::array<RGBA, 2>& strips,
                        const std::array<Rect, 2>& regions, const std::vector<std::string>& names,
                        ReadResult& out, const std::atomic<bool>* cancel, const std::string& profile) {
    (void)regions; // job retains them for whole-ROI signature validation on delivery
    out = ReadResult{};
    const auto rows = BuildRows(strips);
    std::vector<ocr::Recognizer::RowImage> images;
    for (const auto& row : rows) images.push_back({&row.image, row.rect});
    std::vector<ocr::Line> lines;
    std::vector<double> millis;
    if (!recognizer.ReadRows(images, lines, &out.err, 2, cancel, &millis)) return false;
    out.rows = static_cast<int>(rows.size());
    for (double m : millis) out.rowMillis += m;
    out.texts = Texts(rows, lines);
    for (size_t i = 0; i < 2; ++i) {
        if (profile == "vs-team3") {
            // The 3v3 footer is a wide strip that can carry a rank badge or a
            // loading percentage beside the account, and OCR can misread one
            // glyph, so it matches a complete name instead of the whole strip.
            std::string account, read;
            if (FooterAccountLooseText(out.texts[i], names, account, read)) {
                out.values[i] = account;
                out.readText[i] = read;
            }
        } else {
            out.values[i] = FooterAccount(out.texts[i], names);
        }
        // Bind the ENTIRE clean footer ROI via its lettering signature, not a
        // local glyph proof: an appended suffix must revoke the old shorter
        // account, both while pending and after acceptance. No dynamic loading
        // percentage lies in this ROI. Battle glyph evidence stays unchanged.
        out.proofs[i] = nullptr;
    }
    return true;
}

}  // namespace nt::hudtext
