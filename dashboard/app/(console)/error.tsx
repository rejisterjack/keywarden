"use client";

export default function ConsoleError({ retry }: { error: Error; retry: () => void }) {
  return (
    <>
      <h1>Console unavailable</h1>
      <p className="error">This page could not be rendered.</p>
      <div className="row">
        <button type="button" onClick={() => retry()}>
          Try again
        </button>
      </div>
    </>
  );
}
