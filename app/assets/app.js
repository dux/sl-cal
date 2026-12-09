// The one app bundle. Order matters: the fez runtime first, then the app's helpers (each may use
// the ones above it), then the components.

import '@dinoreic/fez'

import './js/request.js'
import './js/postwind.js'
import './js/api.js'
import './fez/user-profile.fez'
import * as TaskView from './js/task_view.js'

import './fez/sys-toast.fez'
import './fez/ui-dialog.fez'
import './fez/ui-icon.fez'
import './fez/ui-avatar.fez'
import './fez/ui-section.fez'
import './fez/api-form.fez'
import './fez/input-datetime.fez'
import './fez/input-date.fez'
import './fez/input-html.fez'
import './fez/input-tags.fez'
import './fez/sub-tasks.fez'

import './fez/space-header.fez'
import './fez/part-task.fez'
import './fez/task-list.fez'
import './fez/task-calendar.fez'
import './fez/task-days.fez'
import './fez/task-new.fez'
import './fez/task-reschedule.fez'
import './fez/task-options.fez'
import './fez/task-dialog.fez'

window.TaskView = TaskView
