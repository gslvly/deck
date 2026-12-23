import { useEffect, useRef, type ReactNode } from 'react'

interface Task { id: number; title: string; done?: boolean }
type Props = { tasks: readonly Task[]; children?: ReactNode; onToggle(id: number): void }

const COLORS = { done: '#6a9955', open: '#ce9178' } as const

function useTitle(count: number): void {
  useEffect(() => { document.title = `还有 ${count} 件` }, [count])
}

export function pick<T extends { id: number }>(items: readonly T[], id: number): T | undefined {
  return items.find((item) => item.id === id)
}

export const TaskList = ({ tasks, children, onToggle }: Props) => {
  const box = useRef<HTMLUListElement>(null)
  const left = tasks.filter((t) => !t.done).length
  useTitle(left)

  // 有新的就滚到底
  useEffect(() => {
    const last = box.current?.querySelector<HTMLElement>('li:last-child')
    if (last) last.scrollIntoView({ behavior: 'smooth' })
  }, [tasks.length])

  return (
    <>
      <h3 className="title">任务（{left}）</h3>
      <ul ref={box}>
        {tasks.map((task: Task) => (
          <li key={task.id} style={{ color: task.done ? COLORS.done : COLORS.open }}>
            <input type="checkbox" checked={!!task.done} onChange={() => onToggle(task.id)} />
            {task.title}
          </li>
        ))}
      </ul>
      {children ?? <Empty text="没了" size={12} />}
    </>
  )
}

function Empty({ text, size }: { text: string; size: number }) {
  return <p style={{ fontSize: size }}>{text}</p>
}
