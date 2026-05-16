import { useEffect, useMemo, useState } from "react";
import { BarChart3, CalendarCheck, ClipboardList, CreditCard, Dumbbell, LogIn, ShieldCheck, Users } from "lucide-react";
import { api } from "./api";

const programs = ["BJJ", "Muay Thai", "Boxing"];
const belts = ["White", "Blue", "Purple", "Brown", "Black"];
const programFilters = ["Semua", ...programs];
const billingFilters = ["Semua", "Aktif", "Mau Habis", "Expired", "Paused", "Belum Diatur"];
const membershipTypes = ["Monthly", "10x Visit", "Private", "Trial"];

const emptyMemberForm = {
  id: "",
  name: "",
  phone: "",
  email: "",
  camp: "",
  programs: ["BJJ"],
  belt: "White",
  password: ""
};

export default function App() {
  const [mode, setMode] = useState("checkin");
  const [token, setToken] = useState(localStorage.getItem("gym.adminToken") || "");
  const [alert, setAlert] = useState("");
  const isAdmin = Boolean(token);

  function notify(message) {
    setAlert(message);
    window.clearTimeout(notify.timer);
    notify.timer = window.setTimeout(() => setAlert(""), 5200);
  }

  function logout() {
    localStorage.removeItem("gym.adminToken");
    setToken("");
    setMode("checkin");
  }

  return (
    <>
      <header className="topbar">
        <p className="eyebrow">Attendance system</p>
      </header>

      <main className="layout">
        <aside className="panel sidebar">
          <div className="brandBlock">
            <div className="brandIcon"><Dumbbell size={25} /></div>
            <div>
              <strong>Front Desk</strong>
              <span>BJJ, Muay Thai, Boxing</span>
            </div>
          </div>

          <nav className="nav">
            <p>Member</p>
            <button className={mode === "checkin" ? "active" : ""} onClick={() => setMode("checkin")}><CalendarCheck size={18} /> Check-in</button>
            <p>Admin</p>
            {!isAdmin && <button className={mode === "login" ? "active" : ""} onClick={() => setMode("login")}><LogIn size={18} /> Login</button>}
            {isAdmin && <button className={mode === "dashboard" ? "active" : ""} onClick={() => setMode("dashboard")}><BarChart3 size={18} /> Dashboard</button>}
            {isAdmin && <button className={mode === "register" ? "active" : ""} onClick={() => setMode("register")}><ShieldCheck size={18} /> Daftar</button>}
            {isAdmin && <button className={mode === "members" ? "active" : ""} onClick={() => setMode("members")}><Users size={18} /> Member</button>}
            {isAdmin && <button className={mode === "checkins" ? "active" : ""} onClick={() => setMode("checkins")}><ClipboardList size={18} /> Absensi</button>}
            {isAdmin && <button className={mode === "billing" ? "active" : ""} onClick={() => setMode("billing")}><CreditCard size={18} /> Billing</button>}
            {isAdmin && <button onClick={logout}><LogIn size={18} /> Logout</button>}
          </nav>
        </aside>

        <section className="content">
          {mode === "checkin" && <CheckinView notify={notify} />}
          {mode === "login" && <LoginView setToken={setToken} setMode={setMode} notify={notify} />}
          {mode === "dashboard" && isAdmin && <DashboardView notify={notify} />}
          {mode === "register" && isAdmin && <MemberFormView notify={notify} />}
          {mode === "members" && isAdmin && <MembersView notify={notify} />}
          {mode === "checkins" && isAdmin && <CheckinsView notify={notify} />}
          {mode === "billing" && isAdmin && <BillingView notify={notify} />}
        </section>
      </main>

      {alert && (
        <div className="alertOverlay" role="status" aria-live="polite" onClick={() => setAlert("")}>
          <div className="alertBox" onClick={(event) => event.stopPropagation()}>
            <strong>{alert}</strong>
            <button type="button" onClick={() => setAlert("")}>OK</button>
          </div>
        </div>
      )}
    </>
  );
}

function CheckinView({ notify }) {
  const [form, setForm] = useState({ phone: "", password: "", program: "" });
  const [member, setMember] = useState(null);
  const [loading, setLoading] = useState(false);

  async function verify(event) {
    event.preventDefault();
    setLoading(true);
    try {
      const data = await api("/api/members/verify", { method: "POST", body: JSON.stringify({ phone: form.phone, password: form.password }) });
      const available = Array.isArray(data.programs) && data.programs.length ? data.programs : [data.program].filter(Boolean);
      setMember({ ...data, programs: available });
      setForm((current) => ({ ...current, program: available[0] || "" }));
      notify(`${data.name} ditemukan. Pilih kelas untuk check-in.`);
    } catch {
      setMember(null);
      notify("Nomor HP atau password salah.");
    } finally {
      setLoading(false);
    }
  }

  async function submit(event) {
    event.preventDefault();
    if (!member) {
      return notify("Verifikasi member dulu sebelum check-in.");
    }

    setLoading(true);
    try {
      const checkin = await api("/api/checkins", { method: "POST", body: JSON.stringify(form) });
      setForm({ phone: "", password: "", program: "" });
      setMember(null);
      notify(`${checkin.name} check-in ${new Date(checkin.checkin_at).toLocaleTimeString("id-ID", { hour: "2-digit", minute: "2-digit" })}`);
    } catch (error) {
      if (error.code === "already_checked_in") {
        notify(`Anda sudah login ${error.program} jam ${new Date(error.checkin_at).toLocaleTimeString("id-ID", { hour: "2-digit", minute: "2-digit" })}`);
      } else if (error.code === "program_not_registered") {
        notify("Kelas tidak terdaftar untuk member ini.");
      } else {
        notify(error.message === "invalid_member_or_password" ? "Nomor HP atau password salah." : "Check-in gagal.");
      }
    } finally {
      setLoading(false);
    }
  }

  return (
    <section className="view">
      <Heading eyebrow="Member" title="Check-in kelas" text="Masukkan nomor HP dan password, lalu pilih kelas sesuai data member." />
      <form className="panel formGrid" onSubmit={member ? submit : verify}>
        <Field label="Nomor HP"><input value={form.phone} onChange={(e) => { setForm({ ...form, phone: e.target.value }); setMember(null); }} required /></Field>
        <Field label="Password"><input type="password" value={form.password} onChange={(e) => { setForm({ ...form, password: e.target.value }); setMember(null); }} required /></Field>
        {member && (
          <Field label="Kelas check-in">
            <Select
              value={form.program}
              onChange={(program) => setForm({ ...form, program })}
              options={member.programs}
              disabled={member.programs.length <= 1}
            />
          </Field>
        )}
        <button className="primaryAction" disabled={loading}>{loading ? "Memproses..." : member ? "Check-in" : "Cari kelas"}</button>
      </form>
    </section>
  );
}

function LoginView({ setToken, setMode, notify }) {
  const [form, setForm] = useState({ username: "", password: "" });

  async function submit(event) {
    event.preventDefault();
    try {
      const result = await api("/api/admin/login", { method: "POST", body: JSON.stringify(form) });
      localStorage.setItem("gym.adminToken", result.token);
      setToken(result.token);
      setMode("dashboard");
      notify("Login admin berhasil.");
    } catch {
      notify("Username atau password admin salah.");
    }
  }

  return (
    <section className="view">
      <Heading eyebrow="Admin" title="Login dashboard" text="Menu admin dipakai untuk daftar member, melihat database, dan memantau absensi." />
      <form className="panel formGrid" onSubmit={submit}>
        <Field label="Username"><input value={form.username} onChange={(e) => setForm({ ...form, username: e.target.value })} required /></Field>
        <Field label="Password"><input type="password" value={form.password} onChange={(e) => setForm({ ...form, password: e.target.value })} required /></Field>
        <button className="primaryAction">Login</button>
      </form>
    </section>
  );
}

function DashboardView({ notify }) {
  const [stats, setStats] = useState(null);

  useEffect(() => {
    api("/api/admin/dashboard").then(setStats).catch(() => notify("Gagal memuat dashboard."));
  }, []);

  const byProgram = Array.isArray(stats?.by_program) ? stats.by_program : [];
  const byDay = Array.isArray(stats?.by_day) ? stats.by_day : [];
  const maxProgram = Math.max(1, ...byProgram.map((item) => item.count));
  const maxDay = Math.max(1, ...byDay.map((item) => item.count));

  return (
    <section className="view">
      <Heading eyebrow="Admin" title="Dashboard" text="Ringkasan member dan check-in minggu ini." />
      <div className="metricGrid">
        <MetricCard label="Total member" value={stats?.total_members ?? 0} />
        <MetricCard label="Check-in hari ini" value={stats?.today_checkins ?? 0} />
        <MetricCard label="Check-in minggu ini" value={stats?.week_checkins ?? 0} />
      </div>
      <div className="dashboardGrid">
        <div className="panel chartPanel">
          <h3>Minggu ini per kelas</h3>
          {byProgram.length === 0 && <p className="empty">Belum ada check-in minggu ini.</p>}
          {byProgram.map((item) => (
            <div className="barRow" key={item.program}>
              <span>{item.program}</span>
              <div className="barTrack"><div className="barFill" style={{ width: `${(item.count / maxProgram) * 100}%` }} /></div>
              <b>{item.count}</b>
            </div>
          ))}
        </div>
        <div className="panel chartPanel">
          <h3>Trend harian</h3>
          <div className="dayBars">
            {byDay.map((item) => (
              <div className="dayBar" key={item.label}>
                <div className="dayFill" style={{ height: `${Math.max(8, (item.count / maxDay) * 100)}%` }} />
                <b>{item.count}</b>
                <span>{item.label}</span>
              </div>
            ))}
          </div>
        </div>
      </div>
    </section>
  );
}

function MetricCard({ label, value }) {
  return (
    <article className="panel metricCard">
      <strong>{value}</strong>
      <span>{label}</span>
    </article>
  );
}

function MemberFormView({ notify, editingMember = null, onSaved, onCancel }) {
  const [form, setForm] = useState(() => toMemberForm(editingMember));

  useEffect(() => {
    setForm(toMemberForm(editingMember));
  }, [editingMember?.id]);

  async function submit(event) {
    event.preventDefault();
    const payload = {
      ...form,
      programs: form.programs,
      program: form.programs.join(",")
    };

    try {
      if (editingMember) {
        const saved = await api(`/api/admin/members/${editingMember.id}`, { method: "PUT", body: JSON.stringify(payload) });
        notify("Data member berhasil diupdate.");
        onSaved?.(saved);
      } else {
        await api("/api/admin/members", { method: "POST", body: JSON.stringify(payload) });
        setForm(emptyMemberForm);
        notify("Member berhasil didaftarkan.");
      }
    } catch (error) {
      notify(error.message === "phone_already_registered" ? "Nomor HP sudah terdaftar." : "Gagal simpan member.");
    }
  }

  const hasBjj = form.programs.includes("BJJ");

  return (
    <section className="view">
      {!editingMember && <Heading eyebrow="Admin" title="Daftar member" text="Pilih satu atau beberapa kelas yang diikuti member." />}
      <form className="panel formGrid" onSubmit={submit}>
        <Field label="Nama"><input value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} required /></Field>
        <Field label="Nomor HP"><input value={form.phone} onChange={(e) => setForm({ ...form, phone: e.target.value })} required /></Field>
        <Field label="Email"><input type="email" value={form.email} onChange={(e) => setForm({ ...form, email: e.target.value })} /></Field>
        <Field label="Camp"><input value={form.camp} placeholder="Contoh: Kemang / BSD / HQ" onChange={(e) => setForm({ ...form, camp: e.target.value })} required /></Field>
        <div className="fieldGroup">
          <span>Kelas</span>
          <div className="checkGrid">
            {programs.map((program) => (
              <label className="checkItem" key={program}>
                <input
                  type="checkbox"
                  checked={form.programs.includes(program)}
                  onChange={() => setForm({ ...form, programs: toggleProgram(form.programs, program) })}
                />
                {program}
              </label>
            ))}
          </div>
        </div>
        {hasBjj && <Field label="Belt BJJ"><Select value={form.belt} onChange={(belt) => setForm({ ...form, belt })} options={belts} /></Field>}
        <Field label={editingMember ? "Password baru (opsional)" : "Password check-in"}>
          <input type="password" minLength={4} value={form.password} onChange={(e) => setForm({ ...form, password: e.target.value })} required={!editingMember} />
        </Field>
        <button className="primaryAction">{editingMember ? "Update member" : "Simpan member"}</button>
        {editingMember && <button className="secondaryAction" type="button" onClick={onCancel}>Batal edit</button>}
      </form>
    </section>
  );
}

function MembersView({ notify }) {
  const [members, setMembers] = useState([]);
  const [programFilter, setProgramFilter] = useState("Semua");
  const [editingMember, setEditingMember] = useState(null);

  useEffect(() => {
    loadMembers();
  }, []);

  function loadMembers() {
    api("/api/admin/members").then((data) => setMembers(Array.isArray(data) ? data : [])).catch(() => notify("Gagal memuat member."));
  }

  const filteredMembers = members.filter((member) => {
    const memberPrograms = getPrograms(member);
    return programFilter === "Semua" || memberPrograms.includes(programFilter);
  });

  return (
    <section className="view">
      <Heading eyebrow="Admin" title="Member aktif" />
      {editingMember && (
        <MemberFormView
          notify={notify}
          editingMember={editingMember}
          onCancel={() => setEditingMember(null)}
          onSaved={(saved) => {
            setEditingMember(null);
            setMembers((current) => current.map((member) => member.id === saved.id ? saved : member));
          }}
        />
      )}
      <div className="toolbar">
        <label>
          Filter program
          <Select value={programFilter} onChange={setProgramFilter} options={programFilters} />
        </label>
      </div>
      <div className="panel list">
        {filteredMembers.length === 0 && <p className="empty">Belum ada member.</p>}
        {filteredMembers.map((member) => (
          <ListItem
            key={member.id}
            title={member.name}
            meta={`${member.phone} · ${member.email || "tanpa email"} · ${member.camp || "tanpa camp"} · Join ${formatDate(member.created_at)} · ${member.belt ? `Belt ${member.belt}` : "Non-BJJ"}`}
            badge={getPrograms(member).join(", ")}
            action={<button className="miniAction" onClick={() => setEditingMember(member)}>Edit</button>}
          />
        ))}
      </div>
    </section>
  );
}

function BillingView({ notify }) {
  const [records, setRecords] = useState([]);
  const [members, setMembers] = useState([]);
  const [filter, setFilter] = useState("Semua");
  const [form, setForm] = useState(() => emptyBillingForm());
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    loadBilling();
    api("/api/admin/members").then((data) => {
      const list = Array.isArray(data) ? data : [];
      setMembers(list);
      if (list.length) {
        setForm((current) => ({ ...current, member_id: current.member_id || list[0].id }));
      }
    }).catch(() => notify("Gagal memuat member."));
  }, []);

  function loadBilling() {
    api("/api/admin/billing").then((data) => setRecords(Array.isArray(data) ? data : [])).catch(() => notify("Gagal memuat billing."));
  }

  async function submit(event) {
    event.preventDefault();
    if (!form.member_id) return notify("Pilih member dulu.");
    setLoading(true);
    try {
      await api(`/api/admin/billing/${form.member_id}`, { method: "PUT", body: JSON.stringify(form) });
      notify("Billing member berhasil disimpan.");
      setForm(emptyBillingForm(form.member_id));
      loadBilling();
    } catch (error) {
      notify(error.message === "invalid_date_range" ? "Tanggal expired tidak boleh sebelum tanggal mulai." : "Gagal simpan billing.");
    } finally {
      setLoading(false);
    }
  }

  function extend(record) {
    const baseDate = record.end_date && new Date(record.end_date) > new Date() ? record.end_date : todayInput();
    const nextEnd = addMonths(baseDate, 1);
    setForm({
      member_id: record.member_id,
      membership_type: record.membership_type || "Monthly",
      start_date: todayInput(),
      end_date: nextEnd,
      status: "active"
    });
  }

  const filteredRecords = records.filter((record) => {
    if (filter === "Semua") return true;
    return statusLabel(record.status) === filter;
  });

  return (
    <section className="view">
      <Heading eyebrow="Admin" title="Billing" text="Atur masa aktif membership dan pantau member yang perlu ditagih." />
      <form className="panel formGrid" onSubmit={submit}>
        <Field label="Member">
          <select value={form.member_id} onChange={(event) => setForm({ ...form, member_id: event.target.value })} required>
            {members.length === 0 && <option value="">Belum ada member</option>}
            {members.map((member) => <option key={member.id} value={member.id}>{member.name} - {member.phone}</option>)}
          </select>
        </Field>
        <Field label="Paket">
          <Select value={form.membership_type} onChange={(membership_type) => setForm({ ...form, membership_type })} options={membershipTypes} />
        </Field>
        <Field label="Tanggal mulai">
          <input type="date" value={form.start_date} onChange={(event) => setForm({ ...form, start_date: event.target.value })} required />
        </Field>
        <Field label="Tanggal expired">
          <input type="date" value={form.end_date} onChange={(event) => setForm({ ...form, end_date: event.target.value })} required />
        </Field>
        <Field label="Status">
          <Select value={form.status} onChange={(status) => setForm({ ...form, status })} options={["active", "paused", "expired"]} />
        </Field>
        <button className="primaryAction" disabled={loading}>{loading ? "Menyimpan..." : "Simpan billing"}</button>
      </form>

      <div className="toolbar">
        <label>
          Filter status
          <Select value={filter} onChange={setFilter} options={billingFilters} />
        </label>
      </div>
      <div className="panel list">
        {filteredRecords.length === 0 && <p className="empty">Belum ada data billing.</p>}
        {filteredRecords.map((record) => (
          <ListItem
            key={record.member_id}
            title={record.name}
            meta={billingMeta(record)}
            badge={statusLabel(record.status)}
            action={<button className="miniAction" onClick={() => extend(record)}>Perpanjang</button>}
          />
        ))}
      </div>
    </section>
  );
}

function CheckinsView({ notify }) {
  const [checkins, setCheckins] = useState([]);
  const [programFilter, setProgramFilter] = useState("Semua");

  useEffect(() => {
    api("/api/admin/checkins").then((data) => setCheckins(Array.isArray(data) ? data : [])).catch(() => notify("Gagal memuat absensi."));
  }, []);

  const filteredCheckins = checkins.filter((item) => programFilter === "Semua" || item.program === programFilter);

  return (
    <section className="view">
      <Heading eyebrow="Admin" title="Riwayat absensi" text="Check-in terbaru dari semua program." />
      <div className="toolbar">
        <label>
          Filter program
          <Select value={programFilter} onChange={setProgramFilter} options={programFilters} />
        </label>
      </div>
      <div className="panel list">
        {filteredCheckins.length === 0 && <p className="empty">Belum ada check-in.</p>}
        {filteredCheckins.map((item) => <ListItem key={item.id} title={item.name} meta={`${item.phone} · ${new Date(item.checkin_at).toLocaleString("id-ID")}`} badge={item.program} />)}
      </div>
    </section>
  );
}

function Heading({ eyebrow, title, text }) {
  return (
    <div className="heading">
      <p className="eyebrow">{eyebrow}</p>
      <h2>{title}</h2>
      {text && <span>{text}</span>}
    </div>
  );
}

function Field({ label, children }) {
  return <label>{label}{children}</label>;
}

function Select({ value, onChange, options, disabled = false }) {
  return <select value={value} disabled={disabled} onChange={(event) => onChange(event.target.value)}>{options.map((option) => <option key={option} value={option}>{option}</option>)}</select>;
}

function ListItem({ title, meta, badge, action }) {
  const klass = useMemo(() => {
    const value = String(badge || "").toLowerCase();
    const variant = badge === "Muay Thai" ? "muay" : badge === "Boxing" || value.includes("expired") ? "boxing" : value.includes("mau") || value.includes("belum") ? "warning" : "";
    return `badge ${variant}`;
  }, [badge]);
  return (
    <article className="listItem">
      <div>
        <strong>{title}</strong>
        <span>{meta}</span>
      </div>
      <div className="itemActions">
        <b className={klass}>{badge}</b>
        {action}
      </div>
    </article>
  );
}

function toMemberForm(member) {
  if (!member) return emptyMemberForm;
  return {
    id: member.id,
    name: member.name || "",
    phone: member.phone || "",
    email: member.email || "",
    camp: member.camp || "",
    programs: getPrograms(member),
    belt: member.belt || "White",
    password: ""
  };
}

function getPrograms(member) {
  if (Array.isArray(member.programs) && member.programs.length) return member.programs;
  return String(member.program || "").split(",").map((item) => item.trim()).filter(Boolean);
}

function toggleProgram(current, program) {
  const next = current.includes(program)
    ? current.filter((item) => item !== program)
    : [...current, program];

  return next.length ? next : current;
}

function emptyBillingForm(memberID = "") {
  return {
    member_id: memberID,
    membership_type: "Monthly",
    start_date: todayInput(),
    end_date: addMonths(todayInput(), 1),
    status: "active"
  };
}

function billingMeta(record) {
  const period = record.start_date && record.end_date ? `${formatDate(record.start_date)} - ${formatDate(record.end_date)}` : "masa aktif belum diatur";
  const days = typeof record.days_left === "number" ? ` · ${record.days_left >= 0 ? `${record.days_left} hari lagi` : `telat ${Math.abs(record.days_left)} hari`}` : "";
  return `${record.phone} · ${record.email || "tanpa email"} · ${record.membership_type || "belum ada paket"} · ${period}${days}`;
}

function statusLabel(status) {
  switch (status) {
    case "active":
      return "Aktif";
    case "expiring":
      return "Mau Habis";
    case "expired":
      return "Expired";
    case "paused":
      return "Paused";
    default:
      return "Belum Diatur";
  }
}

function todayInput() {
  return new Date().toISOString().slice(0, 10);
}

function addMonths(value, months) {
  const date = new Date(`${value}T00:00:00`);
  date.setMonth(date.getMonth() + months);
  return date.toISOString().slice(0, 10);
}

function formatDate(value) {
  if (!value) return "-";
  return new Date(value).toLocaleDateString("id-ID", { day: "2-digit", month: "short", year: "numeric" });
}
