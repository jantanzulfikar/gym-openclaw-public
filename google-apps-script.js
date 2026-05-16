const SPREADSHEET_ID = "PASTE_SPREADSHEET_ID_HERE";

function doPost(e) {
  const body = JSON.parse(e.postData.contents);
  const ss = SpreadsheetApp.openById(SPREADSHEET_ID);

  if (body.type === "member") {
    appendMember(ss, body.payload);
    return json({ ok: true, type: "member" });
  }

  if (body.type === "checkin") {
    appendCheckin(ss, body.payload);
    return json({ ok: true, type: "checkin" });
  }

  return json({ ok: false, error: "Unknown type" });
}

function appendMember(ss, member) {
  const sheet = ensureSheet(ss, "Members", [
    "created_at",
    "member_id",
    "nama",
    "nomor_hp",
    "email",
    "camp",
    "program",
    "belt_bjj"
  ]);

  sheet.appendRow([
    member.created_at,
    member.id,
    member.name,
    member.phone,
    member.email,
    member.camp,
    member.program,
    member.belt
  ]);
}

function appendCheckin(ss, checkin) {
  const sheet = ensureSheet(ss, "Checkins", [
    "checkin_at",
    "checkin_id",
    "member_id",
    "nama",
    "nomor_hp",
    "program"
  ]);

  sheet.appendRow([
    checkin.checkin_at,
    checkin.id,
    checkin.member_id,
    checkin.name,
    checkin.phone,
    checkin.program
  ]);
}

function ensureSheet(ss, name, headers) {
  const sheet = ss.getSheetByName(name) || ss.insertSheet(name);
  if (sheet.getLastRow() === 0) {
    sheet.appendRow(headers);
  }
  return sheet;
}

function json(payload) {
  return ContentService
    .createTextOutput(JSON.stringify(payload))
    .setMimeType(ContentService.MimeType.JSON);
}
