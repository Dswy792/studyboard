import { useRef, useEffect, useState } from "react";
import {
  getDocument,
  GlobalWorkerOptions,
  type PDFDocumentProxy,
} from "pdfjs-dist";
import worker from "pdfjs-dist/build/pdf.worker.min.mjs?url";
import { ChevronLeft, ChevronRight, Minus, Plus } from "lucide-react";

GlobalWorkerOptions.workerSrc = worker;
export default function Pdf({
  url,
  initialPage,
}: {
  url: string;
  initialPage?: string;
}) {
  const [doc, set] = useState<PDFDocumentProxy>();
  const [num, page] = useState(1);
  const [scale, zoom] = useState(1);
  const [width, resize] = useState(0);
  useEffect(() => {
    const host = ref.current;
    if (!host) return;
    const observer = new ResizeObserver(() => resize(host.clientWidth));
    observer.observe(host);
    return () => observer.disconnect();
  }, []);
  const [error, fail] = useState(false);
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const job = getDocument({
      url,
      cMapUrl: "/cmaps/",
      cMapPacked: true,
      standardFontDataUrl: "/standard_fonts/",
      wasmUrl: "/wasm/",
      iccUrl: "/iccs/",
    });
    let live = true;
    job.promise
      .then((d) => {
        if (live) {
          set(d);
          if (initialPage && Number(initialPage) <= d.numPages)
            page(Number(initialPage));
        }
      })
      .catch(() => {
        if (live) fail(true);
      });
    return () => {
      live = false;
      void job.destroy();
    };
  }, [url, initialPage]);
  useEffect(() => {
    if (!doc || !ref.current) return;
    const host = ref.current;
    let stopped = false;
    let cancel = () => {};
    doc
      .getPage(num)
      .then((p) => {
        if (stopped) return;
        const fit = Math.min(
          1,
          Math.max(100, width - 30) / p.getViewport({ scale: 1 }).width,
        );
        const view = p.getViewport({ scale: scale * fit });
        const canvas = document.createElement("canvas");
        const ratio = Math.min(
          devicePixelRatio,
          2,
          4096 / Math.max(view.width, view.height),
        );
        canvas.width = view.width * ratio;
        canvas.height = view.height * ratio;
        canvas.style.width = view.width + "px";
        host.replaceChildren(canvas);
        host.scrollTop = 0;
        const task = p.render({
          canvas,
          viewport: view,
          transform: [ratio, 0, 0, ratio, 0, 0],
        });
        cancel = () => task.cancel();
        return task.promise;
      })
      .catch(() => {
        if (!stopped) fail(true);
      });
    return () => {
      stopped = true;
      cancel();
    };
  }, [doc, num, scale, width]);
  if (error) return <p>无法预览，请下载原文件查看。</p>;
  return (
    <>
      {initialPage && doc && Number(initialPage) > doc.numPages && (
        <small>引用页码超出范围，已打开首页</small>
      )}
      <div className="controls">
        <button
          title="上一页"
          disabled={num === 1}
          onClick={() => page(num - 1)}
        >
          <ChevronLeft />
        </button>
        {num} / {doc?.numPages ?? "…"}
        <button
          title="下一页"
          disabled={!doc || num >= doc.numPages}
          onClick={() => page(num + 1)}
        >
          <ChevronRight />
        </button>
        <button
          title="缩小"
          disabled={scale <= 0.25}
          onClick={() => zoom(scale - 0.25)}
        >
          <Minus />
        </button>
        {Math.round(scale * 100)}%
        <button
          title="放大"
          disabled={scale >= 3}
          onClick={() => zoom(scale + 0.25)}
        >
          <Plus />
        </button>
      </div>
      <div ref={ref} className="pages" />
    </>
  );
}
