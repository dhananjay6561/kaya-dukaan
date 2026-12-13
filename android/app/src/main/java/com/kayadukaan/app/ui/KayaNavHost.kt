package com.kayadukaan.app.ui

import android.widget.Toast
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalResources
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import androidx.navigation.NavHostController
import androidx.navigation.compose.NavHost
import androidx.navigation.compose.composable
import androidx.navigation.compose.rememberNavController
import com.kayadukaan.app.AppContainer
import com.kayadukaan.app.R
import com.kayadukaan.app.ui.contacts.ContactsIntroScreen
import com.kayadukaan.app.ui.contacts.ContactsScreen
import com.kayadukaan.app.ui.contacts.rememberAllowContacts
import com.kayadukaan.app.push.PushTarget
import com.kayadukaan.app.ui.contacts.ContactsViewModel
import com.kayadukaan.app.push.NotificationPrompt
import com.kayadukaan.app.ui.home.HomeScreen
import com.kayadukaan.app.ui.home.HomeViewModel
import com.kayadukaan.app.ui.language.LanguageScreen
import com.kayadukaan.app.ui.login.LoginScreen
import com.kayadukaan.app.ui.login.LoginViewModel
import com.kayadukaan.app.ui.settings.SettingsScreen
import com.kayadukaan.app.ui.settings.SettingsViewModel
import com.kayadukaan.app.ui.shops.ShopPickerScreen
import com.kayadukaan.app.ui.shops.ShopsEvent
import com.kayadukaan.app.ui.shops.ShopsViewModel
import com.kayadukaan.app.ui.splash.SplashIntro
import com.kayadukaan.app.util.Lang
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch

private object Routes {
    const val SPLASH = "splash"
    const val LANGUAGE = "language"
    const val LOGIN = "login"
    const val HOME = "home"
    const val SETTINGS = "settings"
    const val CONTACTS = "contacts"
    const val CONTACTS_INTRO = "contacts_intro"
    const val SHOPS = "shops"
}

private fun NavHostController.startOver(route: String) = navigate(route) {
    popUpTo(0) { inclusive = true }
    launchSingleTop = true
}

@Composable
fun KayaNavHost(container: AppContainer) {
    val nav = rememberNavController()
    val context = LocalContext.current
    val resources = LocalResources.current
    val scope = rememberCoroutineScope()

    // A shop now open on this phone: Home starts over in it.
    fun opened(e: ShopsEvent.Opened) {
        if (e.added) Toast.makeText(context, resources.getString(R.string.shops_added, e.shop.name), Toast.LENGTH_LONG).show()
        if (e.lost) Toast.makeText(context, R.string.shops_gone, Toast.LENGTH_LONG).show()
        nav.startOver(Routes.HOME)
    }

    LaunchedEffect(container) {
        container.loggedOut.collect {
            if (container.sessions.session.first() == null) return@collect
            container.sessions.forget()
            Toast.makeText(context, R.string.error_logged_out, Toast.LENGTH_LONG).show()
            nav.startOver(Routes.LOGIN)
        }
    }

    // A tapped notification opens its screen when signed in; the splash already goes there.
    LaunchedEffect(container) {
        container.openScreen.collect { screen ->
            if (screen == null) return@collect
            container.screenOpened()
            val at = nav.currentDestination?.route
            val signedIn = container.sessions.session.first() != null
            if (screen == PushTarget.NUMBERS) {
                // The khatas whose number is to be chosen; before Home is up, Home opens them.
                if (signedIn && at != null && at != Routes.SPLASH) {
                    nav.navigate(Routes.CONTACTS) { launchSingleTop = true }
                } else {
                    container.numbersAsked = true
                }
                return@collect
            }
            if (at == null || at == Routes.SPLASH || !signedIn) return@collect
            // A notification about another of the number's shops opens that shop.
            if (container.openAskedShop() || at != Routes.HOME) nav.startOver(Routes.HOME)
        }
    }

    NavHost(
        navController = nav,
        startDestination = Routes.SPLASH,
        modifier = Modifier
            .fillMaxSize()
            .background(MaterialTheme.colorScheme.background),
        enterTransition = { fadeIn(tween(300)) },
        exitTransition = { fadeOut(tween(300)) },
    ) {
        composable(Routes.SPLASH) {
            var next by remember { mutableStateOf<String?>(null) }
            var short by remember { mutableStateOf<Boolean?>(null) }
            var played by remember { mutableStateOf(false) }
            LaunchedEffect(Unit) {
                short = container.settings.introPlayed.first()
                container.ready()
                val session = container.sessions.session.first()
                if (session != null) container.openAskedShop()
                next = when {
                    !container.settings.languageChosen.first() -> Routes.LANGUAGE
                    // A shop picked on this phone opens again; otherwise the number's shops are listed.
                    session != null -> if (container.sessions.session.first()?.picked == true) Routes.HOME else Routes.SHOPS
                    else -> Routes.LOGIN
                }
            }
            LaunchedEffect(next, played) {
                val to = next
                if (to != null && played) {
                    container.settings.setIntroPlayed()
                    nav.startOver(to)
                }
            }
            short?.let { s -> SplashIntro(short = s, onDone = { played = true }) }
        }
        composable(Routes.LANGUAGE) {
            LanguageScreen(onChosen = { lang ->
                scope.launch {
                    container.settings.setLanguageChosen()
                    nav.startOver(Routes.LOGIN)
                    Lang.apply(lang)
                }
            })
        }
        composable(Routes.LOGIN) {
            val vm: LoginViewModel = viewModel(factory = viewModelFactory {
                initializer { LoginViewModel(container.auth, container.sessions) }
            })
            LoginScreen(vm, onSignedIn = { nav.startOver(Routes.SHOPS) })
        }
        composable(Routes.SHOPS) {
            val vm: ShopsViewModel = viewModel(factory = viewModelFactory {
                initializer { ShopsViewModel(container.sessions) }
            })
            ShopPickerScreen(vm, onOpened = ::opened)
        }
        composable(Routes.HOME) {
            val vm: HomeViewModel = viewModel(factory = viewModelFactory {
                initializer { HomeViewModel(container.shop, container.sessions, container.events, container.voiceOut, container.settings.kayaVoice) }
            })
            val shops: ShopsViewModel = viewModel(factory = viewModelFactory {
                initializer { ShopsViewModel(container.sessions) }
            })
            HomeScreen(
                vm,
                shops,
                container.settings,
                onSettings = { nav.navigate(Routes.SETTINGS) { launchSingleTop = true } },
                onContacts = { nav.navigate(Routes.CONTACTS) { launchSingleTop = true } },
                onOpened = ::opened,
                onLost = { nav.startOver(Routes.SHOPS) },
            )
            if (container.pushOn) NotificationPrompt(container.sessions, container.settings)
            // Once after signing in, the owner sees why Kaya asks for contacts, before Android asks.
            LaunchedEffect(Unit) {
                if (container.numbersAsked) {
                    container.numbersAsked = false
                    nav.navigate(Routes.CONTACTS) { launchSingleTop = true }
                    return@LaunchedEffect
                }
                val s = container.sessions.session.first()
                if (s?.role == "owner" && !container.settings.contactsExplained.first()) {
                    nav.navigate(Routes.CONTACTS_INTRO) { launchSingleTop = true }
                }
            }
        }
        composable(Routes.CONTACTS_INTRO) {
            fun done(then: String?) = scope.launch {
                container.settings.setContactsExplained()
                nav.popBackStack()
                then?.let { nav.navigate(it) { launchSingleTop = true } }
            }
            val allow = rememberAllowContacts(container.settings) { ok -> done(if (ok) Routes.CONTACTS else null) }
            ContactsIntroScreen(onAllow = allow, onNotNow = { done(null) })
        }
        composable(Routes.SETTINGS) {
            val vm: SettingsViewModel = viewModel(factory = viewModelFactory {
                initializer { SettingsViewModel(container.sessions, container.settings, container.shop) }
            })
            val shops: ShopsViewModel = viewModel(factory = viewModelFactory {
                initializer { ShopsViewModel(container.sessions) }
            })
            SettingsScreen(
                vm,
                shops,
                container.settings,
                onBack = { nav.popBackStack() },
                onLoggedOut = { nav.startOver(Routes.LOGIN) },
                onContacts = { nav.navigate(Routes.CONTACTS) { launchSingleTop = true } },
                onOpened = ::opened,
            )
        }
        composable(Routes.CONTACTS) {
            val vm: ContactsViewModel = viewModel(factory = viewModelFactory {
                initializer { ContactsViewModel(container.numbers, container.sessions) }
            })
            ContactsScreen(vm, container.settings, onBack = { nav.popBackStack() })
        }
    }
}
