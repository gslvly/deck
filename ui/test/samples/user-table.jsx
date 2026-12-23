import React, { useState, useMemo } from 'react'
import PropTypes from 'prop-types'
import { Pager } from './Pager'

const PAGE_SIZE = 20

/**
 * 用户列表
 * @param {Object} props
 * @returns {JSX.Element}
 */
export default function UserTable({ users, onPick, ...rest }) {
  const [page, setPage] = useState(0)
  const [word, setWord] = useState('')
  const shown = useMemo(() => users.filter((u) => u.name.includes(word)), [users, word])

  // 换了词就回到第一页
  const search = (event) => {
    setWord(event.target.value.trim())
    setPage(0)
  }

  if (!users.length) return <p className="empty">没有用户&nbsp;</p>
  return (
    <div className="table" style={{ padding: 8 }} {...rest}>
      <input value={word} onChange={search} placeholder="找人" autoFocus />
      <ul>
        {shown.slice(page * PAGE_SIZE, (page + 1) * PAGE_SIZE).map((user) => (
          <li key={user.id} onClick={() => onPick?.(user)}>
            {user.admin ? <b>{user.name}</b> : `${user.name} (${user.age})`}
          </li>
        ))}
      </ul>
      <Pager.Bar page={page} total={Math.ceil(shown.length / PAGE_SIZE)} onChange={setPage} />
    </div>
  )
}

UserTable.propTypes = { users: PropTypes.array.isRequired, onPick: PropTypes.func }
