import { t } from "../i18n/i18n";
import { CLIENT_MESSAGE_TYPES } from "../wsproto/messages.gen";
import { gameChanged } from "./games";
import { forgetPlayer } from "./gameUi/gameResult";
import { resetSliceCache } from "./gameUi/sliceCache";
import { closeHistory } from "./history";
import { closeLeaderboard } from "./leaderboard";
import { showWarning } from "./notifications";
import { sendMessage } from "./socket";
import { type AppStateShape, batch, emptyGameState, session, setState, state } from "./state";
import { stopGameTimer } from "./timers";
import { clearAccessTokenRefreshSchedule } from "./tokens";
import { log } from "./utils";
import { closeWatchList } from "./watch";

/** Disconnects and removes everything that the server has sent. */
function leaveServer(change: Partial<AppStateShape>): void {
    const { socket } = state;
    batch(() => {
        forgetPlayer();
        setState({
            socket: null,
            connected: false,
            authToken: "",
            gameState: emptyGameState(),
            isSearchingForGame: false,
            entering: false,
            invite: null,
            rematch: null,
            botOffer: null,
            lobby: null,
            ...change,
        });
        gameChanged();
    });
    // The next game is drawn from scratch, even if it looks the same
    resetSliceCache();
    stopGameTimer();
    closeHistory();
    closeLeaderboard();
    closeWatchList();
    socket?.close();
}

/** The player has opened the game in another tab. The session goes on, and so does the game. */
export function giveWayToOtherTab(): void {
    clearAccessTokenRefreshSchedule();
    leaveServer({ otherTab: true });
}

/** Ends the session in this tab only (see signOut in ./auth for the logout button). */
export function logout(isExpired = false) {
    const { guest } = state;
    clearAccessTokenRefreshSchedule();
    setState({ sessionExpired: true });
    // An expired connection may be closed already
    if (!isExpired) sendMessage({ type: CLIENT_MESSAGE_TYPES.LEAVE_LOBBY });

    leaveServer({ playerId: "", username: "", guest: false, otherTab: false });
    // A newer login in another tab has ended this session: what is remembered belongs to that tab
    if (!session.claimedByOtherTab()) session.clear();
    log(t("journal.loggedOut"));

    // Show appropriate message based on logout reason
    if (isExpired && !guest) { // a guest has nothing to sign in with
        showWarning(t("auth.sessionExpired"));
    }
}
