import schedulingDiagnostics from './schedulingDiagnostics'
import rechargeSubscription from './rechargeSubscription'
import registrationIPMonitor from './registrationIPMonitor'
import inviteRewards from './inviteRewards'
import bonusBalanceAdmin from './bonusBalanceAdmin'
import landing from './landing'
import common from './common'
import dashboard from './dashboard'
import channelMonitorV2 from './channelMonitorV2'
import batchImage from './batchImage'
import admin from './admin'
import misc from './misc'
import imageGeneration from './imageGeneration'
import videoGeneration from './videoGeneration'
import videoWorkbench from './videoWorkbench'

import imageSubscription from './imageSubscription'

export default {
  imageSubscription,
  ...rechargeSubscription,
  ...schedulingDiagnostics,
  ...registrationIPMonitor,
  ...inviteRewards,
  ...bonusBalanceAdmin,
  ...landing,
  ...common,
  ...dashboard,
  ...channelMonitorV2,
  ...batchImage,
  admin,
  ...misc,
  ...imageGeneration,
  ...videoGeneration,
  ...videoWorkbench,
}
