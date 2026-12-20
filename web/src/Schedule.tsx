import { useState } from "react";
import {
  ArrowUpRight,
  CalendarDays,
  CalendarClock,
  CheckCircle2,
  Circle,
  Clock3,
  BookOpen,
  GraduationCap,
  AlarmClock,
  ChevronRight,
  RefreshCw,
  MapPin,
  NotebookPen,
  FolderOpen,
} from "lucide-react";
import { base } from "./Reader";
import "./schedule.css";

export type Note = {
  title: string;
  course: string;
  path: string;
  view: string;
  chapter?: string;
  mastery?: number;
  importance?: number;
  total: number;
  completed: number;
  location?: string;
  scope?: string[];
  start?: string;
  end?: string;
};
type Event = {
  kind: "exam" | "deadline" | "task";
  title: string;
  path: string;
  course: string;
  day: string;
  clock?: string;
  due?: string;
  planned?: string;
  done: boolean;
  state: string;
  days: number;
  priority?: string;
};
export type Summary = {
  today: string;
  notes: Record<string, Note>;
  events: Event[];
  issues: string[];
};
type Props = {
  overview: Summary;
  open: (path: string) => void;
  refresh: () => void;
  go: (page: "home" | "planner") => void;
  recent: string[];
  files: string[];
};
const date = (day: string) => new Date(day + "T12:00:00");
const short = (day: string) =>
  day
    ? date(day).toLocaleDateString("zh-CN", { month: "long", day: "numeric" })
    : "";
const weekday = (day: string) =>
  date(day).toLocaleDateString("zh-CN", { weekday: "long" });
export const MASTERY = ["未学", "初识", "理解", "掌握", "熟练"];
const pct = (n: Note) =>
  n.total ? Math.round((100 * n.completed) / n.total) : 0;
function meter(n: Note) {
  return n.total ? (
    <div className="meter" title={n.completed + " / " + n.total}>
      <span style={{ width: pct(n) + "%" }} />
    </div>
  ) : null;
}
function offset(n: number) {
  return n < 0 ? "已过期" : n === 0 ? "今天" : n === 1 ? "明天" : n + " 天后";
}
async function setMastery(path: string, value: number, refresh: () => void, fail: (m: string) => void) {
  try {
    const r = await fetch("/api/notes/mastery", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ path, value }),
    });
    if (!r.ok) throw new Error(await r.text());
    fail("");
    refresh();
  } catch (e) {
    fail(e instanceof Error ? e.message : String(e));
  }
}
function Section({
  name,
  count,
  children,
  more,
}: {
  name: string;
  count?: string | number;
  children: React.ReactNode;
  more?: () => void;
}) {
  return (
    <section className="slice">
      <div className="caption">
        <h2>{name}</h2>
        {count != null && <small>{count}</small>}
        <i />
        {more && (
          <button onClick={more}>
            查看规划 <ChevronRight />
          </button>
        )}
      </div>
      {children}
    </section>
  );
}
function Empty({ children }: { children: React.ReactNode }) {
  return <p className="nothing">{children}</p>;
}
function Row({
  e,
  open,
  today,
  compact = false,
}: {
  e: Event;
  open: Props["open"];
  today: string;
  compact?: boolean;
}) {
  const Icon = e.done
    ? CheckCircle2
    : e.kind === "exam"
      ? GraduationCap
      : e.kind === "deadline"
        ? AlarmClock
        : Circle;
  const late = e.state === "overdue";
  const showDue = e.due && e.due !== e.day;
  const detail = compact
    ? late
      ? e.due === today
        ? "今日逾期"
        : short(e.due || "") + " 已逾期"
      : e.due === today
        ? "今天"
        : short(e.due || "")
    : e.state === "missed"
      ? short(e.planned || "") + " 计划"
      : late
        ? short(e.due || "") + " 截止"
        : e.kind === "exam"
          ? "考试"
          : e.kind === "deadline" || (e.due === e.day && e.due)
            ? "截止"
            : e.priority || "";
  return (
    <button
      className={"taskrow " + e.kind + " " + e.state}
      onClick={() => open(e.path)}
      title={"打开 " + e.path}
    >
      <Icon />
      {e.clock && !compact && <time>{e.clock}</time>}
      <div>
        <strong>{e.title}</strong>
        <div className="meta">
          {e.course || base(e.path).replace(/\.md$/i, "")}
          {showDue && !compact && " · " + short(e.due!) + " 截止"}
          {compact && e.kind === "deadline" && e.clock && " · " + e.clock}
        </div>
      </div>
      {detail && <span>{detail}</span>}
    </button>
  );
}

function Dashboard({ overview: s, open, go, recent, files }: Props) {
  const valid = s.events.filter((e) => !e.done && e.state !== "past");
  const exams = valid.filter((e) => e.kind === "exam");
  const tasks = s.events.filter(
    (e) =>
      e.kind === "task" &&
      (e.planned === s.today || (!e.planned && e.due === s.today)),
  );
  const backlog = valid.filter(
    (e) => e.kind === "task" && !e.planned && !e.due,
  );
  const showBacklog = tasks.length === 0 && backlog.length > 0;
  const deadlines = valid
    .filter((e) => e.due)
    .sort(
      (a, b) =>
        a.due!.localeCompare(b.due!) ||
        Number(b.state === "overdue") - Number(a.state === "overdue"),
    );
  const courses = Object.values(s.notes).filter((n) => n.view === "course");
  const reads = recent.filter((f) => files.includes(f)).slice(0, 5);
  const [expanded, toggle] = useState(false);
  const plan = () => go("planner");
  const suggestions = Object.values(s.notes)
    .filter((n) => n.view === "resource" || n.view === "plan")
    .slice(0, 6)
    .map((n) => n.path);
  const starting = !exams.length && !!suggestions.length;
  const showResources = starting && !deadlines.length;
  return (
    <>
      {!starting && (
        <Section name="考试倒计时" count={exams.length}>
          {exams.length ? (
            <div className="exams">
              {exams.map((e, i) => {
                const n = s.notes[e.path];
                return (
                  <button
                    className="examcard"
                    key={e.path}
                    onClick={() => open(e.path)}
                    title={e.path}
                  >
                    <div className="line">
                      <strong>{e.course || e.title}</strong>
                      <ArrowUpRight />
                    </div>
                    <div className="line">
                      <b>{e.days === 0 ? "今天" : e.days}</b>
                      {e.days > 0 && <span>天</span>}
                      <i />
                      <span>
                        {short(e.day)} {e.clock}
                      </span>
                    </div>
                    <div className="line sub">
                      {n.scope?.length ? "考点掌握" : "全课掌握"}
                      <i />
                      {n.total
                        ? n.completed + " / " + n.total + " · " + pct(n) + "%"
                        : "暂无知识点"}
                    </div>
                    {meter(n)}
                  </button>
                );
              })}
            </div>
          ) : (
            <Empty>
              还没有待考日期。在课程目录中创建考试笔记，填写 date
              后即可查看倒计时。
            </Empty>
          )}
        </Section>
      )}
      <div className="duo">
        <Section
          name={showBacklog ? "待安排" : "今日计划"}
          count={
            showBacklog
              ? backlog.length
              : tasks.filter((t) => t.done).length + " / " + tasks.length
          }
          more={plan}
        >
          {showBacklog || tasks.length ? (
            (showBacklog ? backlog.slice(0, 4) : tasks).map((e, i) => (
              <Row key={i} e={e} open={open} today={s.today} />
            ))
          ) : (
            <Empty>今天没有安排任务。</Empty>
          )}
        </Section>
        {showResources ? (
          <Section name="复习资料">
            {suggestions.map((f) => (
              <button
                className="courseLine resourceLine"
                key={f}
                title={f}
                onClick={() => open(f)}
              >
                <NotebookPen />
                <strong>{s.notes[f].title}</strong>
                <i />
                <ArrowUpRight />
              </button>
            ))}
            {files.includes("使用指南.md") && (
              <button
                className="courseLine resourceLine"
                onClick={() => open("使用指南.md")}
              >
                <BookOpen />
                <strong>如何添加考试和计划</strong>
                <i />
                <ChevronRight />
              </button>
            )}
          </Section>
        ) : (
          <Section name="截止事项" count={deadlines.length} more={plan}>
            {deadlines.length ? (
              deadlines
                .slice(0, 5)
                .map((e, i) => (
                  <Row key={i} e={e} compact open={open} today={s.today} />
                ))
            ) : (
              <Empty>没有待处理的截止事项。</Empty>
            )}
          </Section>
        )}
      </div>
      {courses.length > 0 && (
        <Section name="课程">
          {courses.map((c) => (
            <button
              className="courseLine"
              key={c.path}
              onClick={() => open(c.path)}
            >
              <BookOpen />
              <strong>{c.title}</strong>
              <i />
              {meter(c)}
              <span>
                {c.total
                  ? c.completed + " / " + c.total + " 已掌握"
                  : "暂无知识点"}
              </span>
              <ChevronRight />
            </button>
          ))}
        </Section>
      )}
      <Section name="最近阅读">
        {reads.length ? (
          <div className="recent">
            {reads.map((f) => (
              <button title={f} key={f} onClick={() => open(f)}>
                <NotebookPen />
                {base(f)}
              </button>
            ))}
          </div>
        ) : (
          <Empty>打开过的笔记和课件会在这里显示。</Empty>
        )}
      </Section>
      {s.issues.length > 0 && (
        <details
          className="issue"
          open={expanded}
          onToggle={(e) => toggle(e.currentTarget.open)}
        >
          <summary>有 {s.issues.length} 处资料需要检查</summary>
          {s.issues.map((e, i) => (
            <p key={i}>{e}</p>
          ))}
        </details>
      )}
    </>
  );
}

const categories = [
  ["all", "全部"],
  ["task", "任务"],
  ["deadline", "截止"],
  ["exam", "考试"],
  ["done", "已完成"],
];
function Timeline({ overview: s, open }: Props) {
  const [type, select] = useState("all");
  const [course, filter] = useState("");
  const courses = Array.from(
    new Set(s.events.map((e) => e.course).filter(Boolean)),
  );
  const filtered = s.events.filter(
    (e) =>
      (!course || course === e.course) &&
      (type === "done"
        ? e.done || e.state === "past"
        : !e.done &&
          e.state !== "past" &&
          (type === "all" ||
            (type === "deadline" && e.due) ||
            type === e.kind)),
  );
  const byDue = type === "deadline";
  const day = (e: Event) => (byDue ? e.due : e.day) || "";
  const group = (e: Event) =>
    e.state === "overdue"
      ? "0"
      : !byDue && e.state === "missed"
        ? "1"
        : day(e) || "z";
  const groups = Array.from(Map.groupBy(filtered, group)).sort(([a], [b]) =>
    a.localeCompare(b),
  );
  const next = date(s.today);
  next.setDate(next.getDate() + 1);
  return (
    <>
      <div className="filters">
        <div>
          {categories.map(([id, name]) => (
            <button
              key={id}
              aria-pressed={type === id}
              onClick={() => select(id)}
            >
              {name}
            </button>
          ))}
        </div>
        <select
          aria-label="筛选课程"
          value={course}
          onChange={(e) => filter(e.target.value)}
        >
          <option value="">全部课程</option>
          {courses.map((c) => (
            <option key={c}>{c}</option>
          ))}
        </select>
      </div>
      {!filtered.length && <Empty>当前筛选下没有安排。</Empty>}
      {groups.map(([key, events]) => {
        const name =
          key === "0"
            ? "已逾期"
            : key === "1"
              ? "计划未完成"
              : key === "z"
                ? "未安排"
                : (key === s.today
                    ? "今天 · "
                    : date(key).getTime() === next.getTime()
                      ? "明天 · "
                      : "") +
                  (key.slice(0, 4) === s.today.slice(0, 4)
                    ? ""
                    : key.slice(0, 4) + "年") +
                  short(key) +
                  "  " +
                  weekday(key);
        return (
          <section
            key={key}
            className={
              "dayblock " +
              (key === "0" ? "overdue" : key === s.today ? "now" : "")
            }
          >
            <h2>{name}</h2>
            {events.map((e, i) => (
              <Row
                key={i}
                e={
                  byDue && e.kind === "task"
                    ? {
                        ...e,
                        clock: "",
                        day: day(e),
                        state: e.state === "missed" ? "" : e.state,
                      }
                    : e
                }
                today={s.today}
                open={open}
              />
            ))}
          </section>
        );
      })}
    </>
  );
}
export function Schedule(p: Props & { page: "home" | "planner" }) {
  const d = p.overview.today;
  return (
    <div className="schedule">
      <div className="paper">
        <div className="topline">
          <div>
            <div className="date">
              <CalendarDays />
              {d.slice(0, 4)}年{short(d)} · {weekday(d)}
            </div>
            <h1>{p.page === "home" ? "复习总览" : "复习规划"}</h1>
          </div>
          <i />
          <button title="刷新学习数据" onClick={p.refresh}>
            <RefreshCw />
          </button>
        </div>
        {p.page === "home" ? <Dashboard {...p} /> : <Timeline {...p} />}
      </div>
    </div>
  );
}

export function Metadata({
  overview: s,
  path,
  open,
  refresh,
}: {
  overview: Summary;
  path: string;
  open: Props["open"];
  refresh: () => void;
}) {
  const [err, setErr] = useState("");
  const n = s.notes[path];
  if (!n?.view) return null;
  const event = s.events.find((e) => e.path === path && e.kind !== "task");
  const stats =
    n.total > 0
      ? (["exam", "course", "chapter"].includes(n.view) ? "掌握 " : "完成 ") +
        n.completed +
        " / " +
        n.total +
        " · " +
        pct(n) +
        "%"
      : "";
  const isGroup = n.view === "course" || n.view === "chapter";
  const children = isGroup
    ? Object.values(s.notes).filter(
        (item) =>
          item.course === n.course &&
          (n.view === "course"
            ? item.view === "chapter"
            : item.view === "concept" && item.chapter === n.chapter),
      )
    : [];
  return (
    <div className="metabox">
      <div className="line">
        {n.course && (
          <span>
            <BookOpen />
            {n.course}
          </span>
        )}
        {n.view === "concept" && (
          <>
            <span className="masteryset" title="掌握度，点击即存">
              {[0, 1, 2, 3, 4].map((v) => (
                <button
                  key={v}
                  title={MASTERY[v]}
                  className={v === n.mastery ? "on" : ""}
                  onClick={() => setMastery(n.path, v, refresh, setErr)}
                >
                  {v}
                </button>
              ))}
            </span>
            <span>重要性 {n.importance}/5</span>
            {err && <span className="meterr">{err}</span>}
          </>
        )}
        {event && (
          <span>
            <Clock3 />
            {event.day} {event.clock} ·{" "}
            {event.done
              ? "已完成"
              : event.state === "overdue"
                ? "已逾期"
                : event.state === "past"
                  ? "已结束"
                  : offset(event.days)}
          </span>
        )}
        {n.location && (
          <span>
            <MapPin />
            {n.location}
          </span>
        )}
        {n.view === "exam" && (
          <span>{n.scope?.length ? n.scope.join("、") : "按整门课程统计"}</span>
        )}
        {n.view === "plan" && (n.start || n.end) && (
          <span>
            <CalendarClock />
            {n.start || "待定"} 至 {n.end || "待定"}
          </span>
        )}
        {stats && <span>{stats}</span>}
      </div>
      {children.length > 0 && (
        <details>
          <summary>
            <FolderOpen />
            {n.view === "course" ? "章节" : "知识点"} · {children.length}
          </summary>
          {children.map((c) => (
            <button key={c.path} onClick={() => open(c.path)}>
              {c.title}
              <i />
              {c.view === "chapter"
                ? c.completed + " / " + c.total
                : c.mastery == null
                  ? "未评估"
                  : MASTERY[c.mastery]}
              <ChevronRight />
            </button>
          ))}
        </details>
      )}
    </div>
  );
}
